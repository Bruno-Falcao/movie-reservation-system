package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"movie-reservation-system/internal/dto"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

// TheaterManagementService defines theater and screen operations exposed to administrators.
type TheaterManagementService interface {
	CreateTheater(ctx context.Context, input service.TheaterInput) (*model.Theater, error)
	UpdateTheater(ctx context.Context, id uuid.UUID, input service.TheaterInput) (*model.Theater, error)
	DeleteTheater(ctx context.Context, id uuid.UUID) error
	CreateScreen(ctx context.Context, theaterID uuid.UUID, input service.ScreenInput) (*model.Screen, int, error)
	UpdateScreen(ctx context.Context, id uuid.UUID, input service.ScreenInput) (*model.Screen, error)
	DeleteScreen(ctx context.Context, id uuid.UUID) error
}

// MovieManagementService defines movie operations exposed through administration and public reads.
type MovieManagementService interface {
	CreateMovie(ctx context.Context, input service.MovieInput) (*model.Movie, error)
	UpdateMovie(ctx context.Context, id uuid.UUID, input service.MovieInput) (*model.Movie, error)
	DeleteMovie(ctx context.Context, id uuid.UUID) error
	GetMovie(ctx context.Context, id uuid.UUID) (*model.Movie, error)
	ListMovies(ctx context.Context, page, limit int, genre string) (service.MoviePage, error)
}

// UserManagementService defines administrative user operations.
type UserManagementService interface {
	ListUsers(ctx context.Context, page, limit int) (service.UserPage, error)
	PromoteUser(ctx context.Context, id uuid.UUID) (*model.User, error)
}

// AdminHandler handles administrative theater, screen, movie, and user operations.
type AdminHandler struct {
	theaters TheaterManagementService
	movies   MovieManagementService
	users    UserManagementService
}

// NewAdminHandler creates an AdminHandler with its service dependencies.
func NewAdminHandler(
	theaters TheaterManagementService,
	movies MovieManagementService,
	users UserManagementService,
) *AdminHandler {
	return &AdminHandler{theaters: theaters, movies: movies, users: users}
}

// RegisterRoutes mounts administrator-only routes on a router already protected by admin middleware.
func (h *AdminHandler) RegisterRoutes(router chi.Router) {
	router.Post("/theaters", h.createTheater)
	router.Put("/theaters/{theaterID}", h.updateTheater)
	router.Delete("/theaters/{theaterID}", h.deleteTheater)
	router.Post("/theaters/{theaterID}/screens", h.createScreen)
	router.Put("/screens/{screenID}", h.updateScreen)
	router.Delete("/screens/{screenID}", h.deleteScreen)
	router.Post("/movies", h.createMovie)
	router.Put("/movies/{movieID}", h.updateMovie)
	router.Delete("/movies/{movieID}", h.deleteMovie)
	router.Get("/users", h.listUsers)
	router.Put("/users/{userID}/promote", h.promoteUser)
}

func (h *AdminHandler) createTheater(w http.ResponseWriter, r *http.Request) {
	var request theaterRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	theater, err := h.theaters.CreateTheater(r.Context(), service.TheaterInput{
		Name:     request.Name,
		Location: request.Location,
	})
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, theaterResponseFromModel(theater))
}

func (h *AdminHandler) updateTheater(w http.ResponseWriter, r *http.Request) {
	theaterID, ok := parseUUIDParam(w, r, "theaterID")
	if !ok {
		return
	}
	var request theaterRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	theater, err := h.theaters.UpdateTheater(r.Context(), theaterID, service.TheaterInput{
		Name:     request.Name,
		Location: request.Location,
	})
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, theaterResponseFromModel(theater))
}

func (h *AdminHandler) deleteTheater(w http.ResponseWriter, r *http.Request) {
	theaterID, ok := parseUUIDParam(w, r, "theaterID")
	if !ok {
		return
	}

	if err := h.theaters.DeleteTheater(r.Context(), theaterID); err != nil {
		writeAdminError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandler) createScreen(w http.ResponseWriter, r *http.Request) {
	theaterID, ok := parseUUIDParam(w, r, "theaterID")
	if !ok {
		return
	}
	var request createScreenRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	screen, seatCount, err := h.theaters.CreateScreen(r.Context(), theaterID, service.ScreenInput{
		Name:        request.Name,
		SeatType:    request.SeatType,
		Rows:        request.Rows,
		SeatsPerRow: request.SeatsPerRow,
	})
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, screenResponseFromModel(screen, seatCount))
}

func (h *AdminHandler) updateScreen(w http.ResponseWriter, r *http.Request) {
	screenID, ok := parseUUIDParam(w, r, "screenID")
	if !ok {
		return
	}
	var request updateScreenRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	screen, err := h.theaters.UpdateScreen(r.Context(), screenID, service.ScreenInput{
		Name:     request.Name,
		SeatType: request.SeatType,
	})
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, screenResponseFromModel(screen, 0))
}

func (h *AdminHandler) deleteScreen(w http.ResponseWriter, r *http.Request) {
	screenID, ok := parseUUIDParam(w, r, "screenID")
	if !ok {
		return
	}

	if err := h.theaters.DeleteScreen(r.Context(), screenID); err != nil {
		writeAdminError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandler) createMovie(w http.ResponseWriter, r *http.Request) {
	var request movieRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	movie, err := h.movies.CreateMovie(r.Context(), movieInputFromRequest(request))
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, movieResponseFromModel(movie))
}

func (h *AdminHandler) updateMovie(w http.ResponseWriter, r *http.Request) {
	movieID, ok := parseUUIDParam(w, r, "movieID")
	if !ok {
		return
	}
	var request movieRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	movie, err := h.movies.UpdateMovie(r.Context(), movieID, movieInputFromRequest(request))
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, movieResponseFromModel(movie))
}

func (h *AdminHandler) deleteMovie(w http.ResponseWriter, r *http.Request) {
	movieID, ok := parseUUIDParam(w, r, "movieID")
	if !ok {
		return
	}

	if err := h.movies.DeleteMovie(r.Context(), movieID); err != nil {
		writeAdminError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	pagination := dto.ParsePagination(r)
	page, err := h.users.ListUsers(r.Context(), pagination.Page, pagination.Limit)
	if err != nil {
		writeAdminError(w, err)
		return
	}

	users := make([]adminUserResponse, 0, len(page.Users))
	for _, user := range page.Users {
		users = append(users, adminUserResponseFromModel(&user))
	}
	writeJSON(w, http.StatusOK, userListResponse{
		Data:  users,
		Page:  page.Page,
		Limit: page.Limit,
		Total: page.Total,
	})
}

func (h *AdminHandler) promoteUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := parseUUIDParam(w, r, "userID")
	if !ok {
		return
	}

	user, err := h.users.PromoteUser(r.Context(), userID)
	if err != nil {
		writeAdminError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, adminUserResponseFromModel(user))
}

type theaterRequest struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

type createScreenRequest struct {
	Name        string   `json:"name"`
	SeatType    string   `json:"seat_type"`
	Rows        []string `json:"rows"`
	SeatsPerRow int      `json:"seats_per_row"`
}

type updateScreenRequest struct {
	Name     string `json:"name"`
	SeatType string `json:"seat_type"`
}

type movieRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	PosterURL   string   `json:"poster_url"`
	Genres      []string `json:"genres"`
}

type theaterResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

type screenResponse struct {
	ID        string         `json:"id"`
	TheaterID string         `json:"theater_id"`
	Name      string         `json:"name"`
	SeatType  model.SeatType `json:"seat_type"`
	SeatCount int            `json:"seat_count,omitempty"`
}

type movieResponse struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	PosterURL   string   `json:"poster_url"`
	Genres      []string `json:"genres"`
}

type adminUserResponse struct {
	ID        string     `json:"id"`
	Email     string     `json:"email"`
	Role      model.Role `json:"role"`
	CreatedAt time.Time  `json:"created_at"`
}

type userListResponse struct {
	Data  []adminUserResponse `json:"data"`
	Page  int                 `json:"page"`
	Limit int                 `json:"limit"`
	Total int64               `json:"total"`
}

func movieInputFromRequest(request movieRequest) service.MovieInput {
	return service.MovieInput{
		Title:       request.Title,
		Description: request.Description,
		PosterURL:   request.PosterURL,
		Genres:      request.Genres,
	}
}

func theaterResponseFromModel(theater *model.Theater) theaterResponse {
	return theaterResponse{ID: theater.ID.String(), Name: theater.Name, Location: theater.Location}
}

func screenResponseFromModel(screen *model.Screen, seatCount int) screenResponse {
	return screenResponse{
		ID:        screen.ID.String(),
		TheaterID: screen.TheaterID.String(),
		Name:      screen.Name,
		SeatType:  screen.SeatType,
		SeatCount: seatCount,
	}
}

func movieResponseFromModel(movie *model.Movie) movieResponse {
	return movieResponse{
		ID:          movie.ID.String(),
		Title:       movie.Title,
		Description: movie.Description,
		PosterURL:   movie.PosterURL,
		Genres:      movie.Genres,
	}
}

func adminUserResponseFromModel(user *model.User) adminUserResponse {
	return adminUserResponse{
		ID:        user.ID.String(),
		Email:     user.Email,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	}
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid resource ID"})
		return uuid.Nil, false
	}

	return id, true
}

func writeAdminError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
	case errors.Is(err, repository.ErrTheaterNotFound), errors.Is(err, repository.ErrScreenNotFound),
		errors.Is(err, repository.ErrMovieNotFound), errors.Is(err, repository.ErrUserNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "resource not found"})
	case errors.Is(err, repository.ErrTheaterHasScreens), errors.Is(err, repository.ErrScreenHasShowtimes),
		errors.Is(err, repository.ErrMovieHasShowtimes):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "resource cannot be deleted while it has related records"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}
