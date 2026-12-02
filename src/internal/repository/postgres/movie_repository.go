package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"movieservice/internal/domain"
)

// MovieRepository хранит фильмы в PostgreSQL.
type MovieRepository struct {
	pool *pgxpool.Pool
}

// NewMovieRepository создаёт подключение к PostgreSQL и проверяет его доступность.
func NewMovieRepository(ctx context.Context, dsn string) (*MovieRepository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &MovieRepository{pool: pool}, nil
}

// Pool возвращает пул соединений (нужен для запуска миграций).
func (r *MovieRepository) Pool() *pgxpool.Pool {
	return r.pool
}

// Close закрывает пул соединений.
func (r *MovieRepository) Close() {
	r.pool.Close()
}

// UpsertMovies сохраняет фильмы, обновляя уже существующие записи.
func (r *MovieRepository) UpsertMovies(ctx context.Context, movies []domain.Movie) error {
	if len(movies) == 0 {
		return nil
	}

	batch := &pgx.Batch{}
	for _, m := range movies {
		batch.Queue(`
			INSERT INTO movies (id, title, year, director)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET
				title = EXCLUDED.title,
				year = EXCLUDED.year,
				director = EXCLUDED.director`,
			m.ID, m.Title, m.Year, m.Director)
	}

	results := r.pool.SendBatch(ctx, batch)
	defer results.Close()

	for range movies {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("upsert movies: %w", err)
		}
	}
	return nil
}

// ExistingIDs возвращает множество id фильмов, уже сохранённых в БД.
func (r *MovieRepository) ExistingIDs(ctx context.Context) (map[int]struct{}, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM movies`)
	if err != nil {
		return nil, fmt.Errorf("select existing ids: %w", err)
	}
	defer rows.Close()

	ids := make(map[int]struct{})
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan existing id: %w", err)
		}
		ids[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate existing ids: %w", err)
	}
	return ids, nil
}

// GetMovie возвращает фильм по id.
func (r *MovieRepository) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	var m domain.Movie
	err := r.pool.QueryRow(ctx,
		`SELECT id, title, year, director FROM movies WHERE id = $1`, id,
	).Scan(&m.ID, &m.Title, &m.Year, &m.Director)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Movie{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Movie{}, fmt.Errorf("select movie: %w", err)
	}
	return m, nil
}

// GetMovies возвращает фильмы из диапазона [from; to] в порядке id.
func (r *MovieRepository) GetMovies(ctx context.Context, from, to int) ([]domain.Movie, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, title, year, director FROM movies
		 WHERE id BETWEEN $1 AND $2 ORDER BY id`, from, to)
	if err != nil {
		return nil, fmt.Errorf("select movies: %w", err)
	}
	defer rows.Close()

	movies := make([]domain.Movie, 0)
	for rows.Next() {
		var m domain.Movie
		if err := rows.Scan(&m.ID, &m.Title, &m.Year, &m.Director); err != nil {
			return nil, fmt.Errorf("scan movie: %w", err)
		}
		movies = append(movies, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate movies: %w", err)
	}
	return movies, nil
}

// GetLastMovie возвращает фильм с наибольшим id.
func (r *MovieRepository) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	var m domain.Movie
	err := r.pool.QueryRow(ctx,
		`SELECT id, title, year, director FROM movies ORDER BY id DESC LIMIT 1`,
	).Scan(&m.ID, &m.Title, &m.Year, &m.Director)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Movie{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Movie{}, fmt.Errorf("select last movie: %w", err)
	}
	return m, nil
}
