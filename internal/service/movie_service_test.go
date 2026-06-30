package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

func TestMovieServiceCreateNormalizesGenres(t *testing.T) {
	store := &movieStoreStub{}
	service := NewMovieService(store)

	movie, err := service.CreateMovie(context.Background(), MovieInput{
		Title:       "  Arrival  ",
		Description: "  A science-fiction drama. ",
		PosterURL:   " https://example.com/poster.jpg ",
		Genres:      []string{"Sci-Fi", " drama ", "sci-fi", ""},
	})
	if err != nil {
		t.Fatalf("create movie: %v", err)
	}

	if movie.Title != "Arrival" || movie.Description != "A science-fiction drama." {
		t.Fatalf("expected trimmed movie data, got %#v", movie)
	}
	if len(movie.Genres) != 2 || movie.Genres[0] != "sci-fi" || movie.Genres[1] != "drama" {
		t.Fatalf("expected normalized genres, got %#v", movie.Genres)
	}
}

func TestMovieServiceListAndDelete(t *testing.T) {
	tests := []struct {
		name          string
		hasShowtimes  bool
		wantDeleteErr error
	}{
		{
			name:         "deletes movie without showtimes",
			hasShowtimes: false,
		},
		{
			name:          "blocks movie with showtimes",
			hasShowtimes:  true,
			wantDeleteErr: repository.ErrMovieHasShowtimes,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &movieStoreStub{hasShowtimes: tt.hasShowtimes}
			service := NewMovieService(store)

			err := service.DeleteMovie(context.Background(), uuid.New())
			if tt.wantDeleteErr != nil {
				if !errors.Is(err, tt.wantDeleteErr) {
					t.Fatalf("expected error %v, got %v", tt.wantDeleteErr, err)
				}
				if store.deleteCalled {
					t.Fatal("movie deletion must not be attempted when showtimes exist")
				}
				return
			}
			if err != nil {
				t.Fatalf("delete movie: %v", err)
			}
			if !store.deleteCalled {
				t.Fatal("expected movie deletion")
			}
		})
	}

	store := &movieStoreStub{movies: []model.Movie{{Title: "Arrival"}}, total: 1}
	service := NewMovieService(store)
	page, err := service.ListMovies(context.Background(), 2, 10, " Sci-Fi ")
	if err != nil {
		t.Fatalf("list movies: %v", err)
	}
	if store.offset != 10 || store.limit != 10 || store.genre != "sci-fi" {
		t.Fatalf("unexpected list query: offset=%d limit=%d genre=%q", store.offset, store.limit, store.genre)
	}
	if page.Page != 2 || page.Total != 1 {
		t.Fatalf("unexpected movie page: %#v", page)
	}
}

type movieStoreStub struct {
	movies       []model.Movie
	total        int64
	hasShowtimes bool
	deleteCalled bool
	offset       int
	limit        int
	genre        string
}

func (s *movieStoreStub) Create(_ context.Context, _ *model.Movie) error { return nil }

func (s *movieStoreStub) FindByID(_ context.Context, _ uuid.UUID) (*model.Movie, error) {
	return nil, repository.ErrMovieNotFound
}

func (s *movieStoreStub) Update(_ context.Context, _ *model.Movie) error { return nil }

func (s *movieStoreStub) Delete(_ context.Context, _ uuid.UUID) error {
	s.deleteCalled = true
	return nil
}

func (s *movieStoreStub) HasShowtimes(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.hasShowtimes, nil
}

func (s *movieStoreStub) List(_ context.Context, offset, limit int, genre string) ([]model.Movie, int64, error) {
	s.offset = offset
	s.limit = limit
	s.genre = genre
	return s.movies, s.total, nil
}

var _ repository.MovieStore = (*movieStoreStub)(nil)
