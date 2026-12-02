package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"movieservice/internal/domain"
)

// describeFetchError возвращает безопасное для клиента описание ошибки загрузки
// (без URL и других внутренних деталей).
func describeFetchError(err error) string {
	var statusErr *domain.StatusError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "not found"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, domain.ErrBadResponse):
		return "invalid response from stand"
	case errors.As(err, &statusErr):
		return statusErr.Error()
	default:
		return "stand is unavailable"
	}
}

type movieService struct {
	provider MovieProvider
	repo     MovieRepository
}

// NewMovieService создает новый экземпляр сервиса фильмов
func NewMovieService(provider MovieProvider, repo MovieRepository) MovieService {
	return &movieService{
		provider: provider,
		repo:     repo,
	}
}

func (s *movieService) LoadMovies(ctx context.Context, from, to int) (*LoadResult, error) {
	if from < 1 || to < from {
		return nil, domain.ErrInvalidRange
	}
	if to-from+1 > domain.MaxBatch {
		return nil, domain.ErrRangeTooLarge
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	stored, err := s.repo.GetMovies(ctx, from, to)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]domain.Movie, len(stored))
	for _, m := range stored {
		byID[m.ID] = m
	}

	n := to - from + 1
	res := &LoadResult{
		Movies:  make([]*domain.Movie, 0, len(stored)),
		Errors:  make([]domain.LoadError, 0, n-len(stored)),
		Entries: make([]Entry, 0, n),
	}
	for id := from; id <= to; id++ {
		if m, ok := byID[id]; ok {
			movie := m
			res.Movies = append(res.Movies, &movie)
			res.Entries = append(res.Entries, Entry{Movie: &movie})
			continue
		}
		loadErr := domain.LoadError{ID: id, Error: "not found"}
		res.Errors = append(res.Errors, loadErr)
		res.Entries = append(res.Entries, Entry{Err: &loadErr})
	}
	return res, nil
}

func (s *movieService) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.repo.GetLastMovie(ctx)
}

// Sync находит последний доступный фильм на стенде и сохраняет в БД все
// отсутствующие фильмы. Уже сохранённые фильмы повторно не загружаются.
func (s *movieService) Sync(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	last, err := s.findLastOnStand(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find last movie on stand: %w", err)
	}

	existing, err := s.repo.ExistingIDs(ctx)
	if err != nil {
		return fmt.Errorf("load existing movie ids: %w", err)
	}

	missing := make([]int, 0, last.ID)
	for id := 1; id <= last.ID; id++ {
		if _, ok := existing[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	movies := s.fetchMissing(ctx, missing)
	if err := s.repo.UpsertMovies(ctx, movies); err != nil {
		return fmt.Errorf("save movies: %w", err)
	}
	return nil
}

// fetchMissing загружает фильмы со стенда параллельно, пропуская неудачные id.
func (s *movieService) fetchMissing(ctx context.Context, ids []int) []domain.Movie {
	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup

	loaded := make([]domain.Movie, len(ids))
	errs := make([]error, len(ids))

	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m, err := s.provider.GetMovie(ctx, id)
			if err != nil {
				errs[i] = err
				return
			}
			loaded[i] = m
		}(i, id)
	}
	wg.Wait()

	movies := make([]domain.Movie, 0, len(ids))
	for i, err := range errs {
		if err != nil {
			log.Printf("sync movie %d: %s", ids[i], describeFetchError(err))
			continue
		}
		movies = append(movies, loaded[i])
	}
	return movies
}

// findLastOnStand находит фильм с максимальным id на внешнем стенде.
func (s *movieService) findLastOnStand(ctx context.Context) (domain.Movie, error) {
	first, err := s.provider.GetMovie(ctx, 1)
	if err != nil {
		return domain.Movie{}, err
	}
	last := first
	lo, hi := 1, 2
	for {
		if hi > 1_000_000 {
			break
		}
		m, err := s.provider.GetMovie(ctx, hi)
		if errors.Is(err, domain.ErrNotFound) {
			break
		}
		if err != nil {
			return domain.Movie{}, err
		}
		last = m
		lo, hi = hi, hi*2
	}
	for lo < hi-1 {
		mid := (lo + hi) / 2
		m, err := s.provider.GetMovie(ctx, mid)
		if errors.Is(err, domain.ErrNotFound) {
			hi = mid
			continue
		}
		if err != nil {
			return domain.Movie{}, err
		}
		lo, last = mid, m
	}
	return last, nil
}
