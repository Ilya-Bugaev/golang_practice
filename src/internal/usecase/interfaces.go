package usecase

import (
	"context"
	"movieservice/internal/domain"
)

// MovieProvider интерфейс для получения фильма из внешнего источника
type MovieProvider interface {
	GetMovie(ctx context.Context, id int) (domain.Movie, error)
}

// MovieRepository интерфейс хранилища фильмов
type MovieRepository interface {
	UpsertMovies(ctx context.Context, movies []domain.Movie) error
	ExistingIDs(ctx context.Context) (map[int]struct{}, error)
	GetMovies(ctx context.Context, from, to int) ([]domain.Movie, error)
	GetLastMovie(ctx context.Context) (domain.Movie, error)
}

// MovieUseCase интерфейс бизнес-логики работы с фильмами
type MovieUseCase interface {
	LoadMovies(ctx context.Context, from, to int) (*LoadResult, error)
	GetLastMovie(ctx context.Context) (domain.Movie, error)
}

// MovieService - бизнес-логика работы с фильмами и синхронизацией с внешним стендом.
type MovieService interface {
	MovieUseCase
	Sync(ctx context.Context) error
}
