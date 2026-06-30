package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

// MovieInput contains a full mutable movie representation.
type MovieInput struct {
	Title       string
	Description string
	PosterURL   string
	Genres      []string
}

// MoviePage is a paginated movie result.
type MoviePage struct {
	Movies []model.Movie
	Total  int64
	Page   int
	Limit  int
}

// MovieService coordinates movie administration and public reads.
type MovieService struct {
	movies repository.MovieStore
}

// NewMovieService creates a MovieService with its persistence dependency.
func NewMovieService(movies repository.MovieStore) *MovieService {
	return &MovieService{movies: movies}
}

// CreateMovie validates and stores a movie.
func (s *MovieService) CreateMovie(ctx context.Context, input MovieInput) (*model.Movie, error) {
	movie, err := movieFromInput(input)
	if err != nil {
		return nil, err
	}
	if err := s.movies.Create(ctx, movie); err != nil {
		return nil, fmt.Errorf("create movie: %w", err)
	}

	return movie, nil
}

// UpdateMovie replaces a movie's mutable fields.
func (s *MovieService) UpdateMovie(ctx context.Context, id uuid.UUID, input MovieInput) (*model.Movie, error) {
	movie, err := movieFromInput(input)
	if err != nil {
		return nil, err
	}
	movie.ID = id
	if err := s.movies.Update(ctx, movie); err != nil {
		return nil, fmt.Errorf("update movie: %w", err)
	}

	return movie, nil
}

// DeleteMovie removes a movie only when it has no showtime history.
func (s *MovieService) DeleteMovie(ctx context.Context, id uuid.UUID) error {
	hasShowtimes, err := s.movies.HasShowtimes(ctx, id)
	if err != nil {
		return fmt.Errorf("check movie showtimes: %w", err)
	}
	if hasShowtimes {
		return repository.ErrMovieHasShowtimes
	}

	if err := s.movies.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete movie: %w", err)
	}

	return nil
}

// GetMovie returns a public movie representation by UUID.
func (s *MovieService) GetMovie(ctx context.Context, id uuid.UUID) (*model.Movie, error) {
	movie, err := s.movies.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find movie: %w", err)
	}

	return movie, nil
}

// ListMovies returns a normalized, paginated movie list, optionally filtered by genre.
func (s *MovieService) ListMovies(ctx context.Context, page, limit int, genre string) (MoviePage, error) {
	genre = strings.ToLower(strings.TrimSpace(genre))
	offset := (page - 1) * limit
	movies, total, err := s.movies.List(ctx, offset, limit, genre)
	if err != nil {
		return MoviePage{}, fmt.Errorf("list movies: %w", err)
	}

	return MoviePage{Movies: movies, Total: total, Page: page, Limit: limit}, nil
}

func movieFromInput(input MovieInput) (*model.Movie, error) {
	title := strings.TrimSpace(input.Title)
	description := strings.TrimSpace(input.Description)
	posterURL := strings.TrimSpace(input.PosterURL)
	if title == "" || description == "" {
		return nil, ErrInvalidInput
	}

	genres := normalizeGenres(input.Genres)
	return &model.Movie{
		BaseModel:   model.BaseModel{ID: uuid.New()},
		Title:       title,
		Description: description,
		PosterURL:   posterURL,
		Genres:      genres,
	}, nil
}

func normalizeGenres(rawGenres []string) []string {
	genres := make([]string, 0, len(rawGenres))
	seenGenres := make(map[string]struct{}, len(rawGenres))
	for _, rawGenre := range rawGenres {
		genre := strings.ToLower(strings.TrimSpace(rawGenre))
		if genre == "" {
			continue
		}
		if _, exists := seenGenres[genre]; exists {
			continue
		}
		seenGenres[genre] = struct{}{}
		genres = append(genres, genre)
	}

	return genres
}
