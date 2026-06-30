package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"movie-reservation-system/internal/dto"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

// PublicMovieService defines the movie reads available without authentication.
type PublicMovieService interface {
	GetMovie(ctx context.Context, id uuid.UUID) (*model.Movie, error)
	ListMovies(ctx context.Context, page, limit int, genre string) (service.MoviePage, error)
}

// MovieHandler handles public movie catalog requests.
type MovieHandler struct {
	movies PublicMovieService
}

// NewMovieHandler creates a MovieHandler with its service dependency.
func NewMovieHandler(movies PublicMovieService) *MovieHandler {
	return &MovieHandler{movies: movies}
}

// RegisterPublicRoutes mounts public movie catalog routes.
func (h *MovieHandler) RegisterPublicRoutes(router chi.Router) {
	router.Get("/movies", h.listMovies)
	router.Get("/movies/", h.listMovies)
	router.Get("/movies/{movieID}", h.getMovie)
}

func (h *MovieHandler) listMovies(w http.ResponseWriter, r *http.Request) {
	pagination := dto.ParsePagination(r)
	page, err := h.movies.ListMovies(r.Context(), pagination.Page, pagination.Limit, r.URL.Query().Get("genre"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		return
	}

	movies := make([]movieResponse, 0, len(page.Movies))
	for _, movie := range page.Movies {
		movies = append(movies, movieResponseFromModel(&movie))
	}
	writeJSON(w, http.StatusOK, movieListResponse{
		Data:  movies,
		Page:  page.Page,
		Limit: page.Limit,
		Total: page.Total,
	})
}

func (h *MovieHandler) getMovie(w http.ResponseWriter, r *http.Request) {
	movieID, ok := parseUUIDParam(w, r, "movieID")
	if !ok {
		return
	}

	movie, err := h.movies.GetMovie(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, repository.ErrMovieNotFound) {
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "movie not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusOK, movieResponseFromModel(movie))
}

type movieListResponse struct {
	Data  []movieResponse `json:"data"`
	Page  int             `json:"page"`
	Limit int             `json:"limit"`
	Total int64           `json:"total"`
}
