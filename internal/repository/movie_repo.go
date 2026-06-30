package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"movie-reservation-system/internal/model"
)

var (
	// ErrMovieNotFound indicates that no movie matches the requested UUID.
	ErrMovieNotFound = errors.New("movie not found")
	// ErrMovieHasShowtimes prevents deleting a movie with historical or upcoming showtimes.
	ErrMovieHasShowtimes = errors.New("movie has showtimes")
)

// MovieStore defines movie persistence operations.
type MovieStore interface {
	Create(ctx context.Context, movie *model.Movie) error
	FindByID(ctx context.Context, id uuid.UUID) (*model.Movie, error)
	Update(ctx context.Context, movie *model.Movie) error
	Delete(ctx context.Context, id uuid.UUID) error
	HasShowtimes(ctx context.Context, id uuid.UUID) (bool, error)
	List(ctx context.Context, offset, limit int, genre string) ([]model.Movie, int64, error)
}

// GormMovieRepository persists movies through GORM.
type GormMovieRepository struct {
	db *gorm.DB
}

// NewGormMovieRepository creates a MovieStore backed by the given GORM connection.
func NewGormMovieRepository(db *gorm.DB) *GormMovieRepository {
	return &GormMovieRepository{db: db}
}

// Create stores a new movie.
func (r *GormMovieRepository) Create(ctx context.Context, movie *model.Movie) error {
	if err := r.db.WithContext(ctx).Create(movie).Error; err != nil {
		return fmt.Errorf("create movie: %w", err)
	}

	return nil
}

// FindByID returns a movie by UUID.
func (r *GormMovieRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.Movie, error) {
	var movie model.Movie
	if err := r.db.WithContext(ctx).First(&movie, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMovieNotFound
		}

		return nil, fmt.Errorf("find movie by ID: %w", err)
	}

	return &movie, nil
}

// Update updates a movie's mutable fields.
func (r *GormMovieRepository) Update(ctx context.Context, movie *model.Movie) error {
	result := r.db.WithContext(ctx).Model(&model.Movie{}).Where("id = ?", movie.ID).
		Select("Title", "Description", "PosterURL", "Genres").Updates(movie)
	if result.Error != nil {
		return fmt.Errorf("update movie: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrMovieNotFound
	}

	return nil
}

// Delete removes a movie with no showtimes.
func (r *GormMovieRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&model.Movie{}, "id = ?", id)
	if result.Error != nil {
		return fmt.Errorf("delete movie: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrMovieNotFound
	}

	return nil
}

// HasShowtimes reports whether a movie has any historical, current, or future showtimes.
func (r *GormMovieRepository) HasShowtimes(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Showtime{}).Where("movie_id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("count movie showtimes: %w", err)
	}

	return count > 0, nil
}

// List returns a page of movies, optionally filtered by a normalized genre.
func (r *GormMovieRepository) List(ctx context.Context, offset, limit int, genre string) ([]model.Movie, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Movie{})
	if genre != "" {
		genreFilter, err := json.Marshal([]string{genre})
		if err != nil {
			return nil, 0, fmt.Errorf("encode genre filter: %w", err)
		}
		query = query.Where("genres @> ?::jsonb", string(genreFilter))
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count movies: %w", err)
	}

	var movies []model.Movie
	if err := query.Order("title ASC, id ASC").Offset(offset).Limit(limit).Find(&movies).Error; err != nil {
		return nil, 0, fmt.Errorf("list movies: %w", err)
	}

	return movies, total, nil
}
