package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

const dateFormat = "2006-01-02"

// ShowtimeManagementService defines showtime operations exposed through HTTP.
type ShowtimeManagementService interface {
	CreateShowtime(ctx context.Context, input service.ShowtimeInput) (*model.Showtime, error)
	UpdateShowtime(ctx context.Context, id uuid.UUID, input service.ShowtimeUpdateInput) (*model.Showtime, error)
	DeleteShowtime(ctx context.Context, id uuid.UUID) error
	ListMovieShowtimes(ctx context.Context, movieID uuid.UUID, date time.Time) ([]model.Showtime, error)
	GetAvailableSeats(ctx context.Context, showtimeID uuid.UUID) ([]repository.SeatAvailability, error)
}

// ShowtimeHandler handles administrative and user-facing showtime endpoints.
type ShowtimeHandler struct {
	showtimes ShowtimeManagementService
}

// NewShowtimeHandler creates a ShowtimeHandler with its service dependency.
func NewShowtimeHandler(showtimes ShowtimeManagementService) *ShowtimeHandler {
	return &ShowtimeHandler{showtimes: showtimes}
}

// RegisterAdminRoutes mounts showtime administration routes on an admin-protected router.
func (h *ShowtimeHandler) RegisterAdminRoutes(router chi.Router) {
	router.Post("/showtimes", h.createShowtime)
	router.Put("/showtimes/{showtimeID}", h.updateShowtime)
	router.Delete("/showtimes/{showtimeID}", h.deleteShowtime)
}

// RegisterMovieRoutes mounts public showtime-listing routes beneath movie resources.
func (h *ShowtimeHandler) RegisterMovieRoutes(router chi.Router) {
	router.Get("/movies/{movieID}/showtimes", h.listMovieShowtimes)
}

// RegisterUserRoutes mounts authenticated seat-availability routes.
func (h *ShowtimeHandler) RegisterUserRoutes(router chi.Router) {
	router.Get("/{showtimeID}/seats", h.listAvailableSeats)
}

func (h *ShowtimeHandler) createShowtime(w http.ResponseWriter, r *http.Request) {
	var request createShowtimeRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	movieID, err := uuid.Parse(request.MovieID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid movie ID"})
		return
	}
	screenID, err := uuid.Parse(request.ScreenID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid screen ID"})
		return
	}

	showtime, err := h.showtimes.CreateShowtime(r.Context(), service.ShowtimeInput{
		MovieID:     movieID,
		ScreenID:    screenID,
		StartTime:   request.StartTime,
		EndTime:     request.EndTime,
		TicketPrice: request.TicketPrice,
	})
	if err != nil {
		writeShowtimeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, showtimeResponseFromModel(showtime))
}

func (h *ShowtimeHandler) updateShowtime(w http.ResponseWriter, r *http.Request) {
	showtimeID, ok := parseUUIDParam(w, r, "showtimeID")
	if !ok {
		return
	}
	var request updateShowtimeRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	showtime, err := h.showtimes.UpdateShowtime(r.Context(), showtimeID, service.ShowtimeUpdateInput{
		StartTime:   request.StartTime,
		EndTime:     request.EndTime,
		TicketPrice: request.TicketPrice,
	})
	if err != nil {
		writeShowtimeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, showtimeResponseFromModel(showtime))
}

func (h *ShowtimeHandler) deleteShowtime(w http.ResponseWriter, r *http.Request) {
	showtimeID, ok := parseUUIDParam(w, r, "showtimeID")
	if !ok {
		return
	}

	if err := h.showtimes.DeleteShowtime(r.Context(), showtimeID); err != nil {
		writeShowtimeError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ShowtimeHandler) listMovieShowtimes(w http.ResponseWriter, r *http.Request) {
	movieID, ok := parseUUIDParam(w, r, "movieID")
	if !ok {
		return
	}
	date, err := time.Parse(dateFormat, r.URL.Query().Get("date"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "date must use YYYY-MM-DD"})
		return
	}

	showtimes, err := h.showtimes.ListMovieShowtimes(r.Context(), movieID, date)
	if err != nil {
		writeShowtimeError(w, err)
		return
	}

	response := make([]showtimeResponse, 0, len(showtimes))
	for _, showtime := range showtimes {
		response = append(response, showtimeResponseFromModel(&showtime))
	}
	writeJSON(w, http.StatusOK, showtimeListResponse{Data: response})
}

func (h *ShowtimeHandler) listAvailableSeats(w http.ResponseWriter, r *http.Request) {
	showtimeID, ok := parseUUIDParam(w, r, "showtimeID")
	if !ok {
		return
	}

	seats, err := h.showtimes.GetAvailableSeats(r.Context(), showtimeID)
	if err != nil {
		writeShowtimeError(w, err)
		return
	}

	response := make([]seatAvailabilityResponse, 0, len(seats))
	for _, seat := range seats {
		response = append(response, seatAvailabilityResponse{
			ID:        seat.ID.String(),
			ScreenID:  seat.ScreenID.String(),
			Row:       seat.Row,
			Number:    seat.Number,
			Available: seat.Available,
		})
	}
	writeJSON(w, http.StatusOK, seatAvailabilityListResponse{Data: response})
}

type createShowtimeRequest struct {
	MovieID     string          `json:"movie_id"`
	ScreenID    string          `json:"screen_id"`
	StartTime   time.Time       `json:"start_time"`
	EndTime     time.Time       `json:"end_time"`
	TicketPrice decimal.Decimal `json:"ticket_price"`
}

type updateShowtimeRequest struct {
	StartTime   time.Time       `json:"start_time"`
	EndTime     time.Time       `json:"end_time"`
	TicketPrice decimal.Decimal `json:"ticket_price"`
}

type showtimeResponse struct {
	ID          string          `json:"id"`
	MovieID     string          `json:"movie_id"`
	Screen      showtimeScreen  `json:"screen"`
	StartTime   time.Time       `json:"start_time"`
	EndTime     time.Time       `json:"end_time"`
	TicketPrice decimal.Decimal `json:"ticket_price"`
}

type showtimeScreen struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	SeatType model.SeatType `json:"seat_type"`
}

type showtimeListResponse struct {
	Data []showtimeResponse `json:"data"`
}

type seatAvailabilityResponse struct {
	ID        string `json:"id"`
	ScreenID  string `json:"screen_id"`
	Row       string `json:"row"`
	Number    int    `json:"number"`
	Available bool   `json:"available"`
}

type seatAvailabilityListResponse struct {
	Data []seatAvailabilityResponse `json:"data"`
}

func showtimeResponseFromModel(showtime *model.Showtime) showtimeResponse {
	return showtimeResponse{
		ID:      showtime.ID.String(),
		MovieID: showtime.MovieID.String(),
		Screen: showtimeScreen{
			ID:       showtime.Screen.ID.String(),
			Name:     showtime.Screen.Name,
			SeatType: showtime.Screen.SeatType,
		},
		StartTime:   showtime.StartTime,
		EndTime:     showtime.EndTime,
		TicketPrice: showtime.TicketPrice,
	}
}

func writeShowtimeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
	case errors.Is(err, repository.ErrMovieNotFound), errors.Is(err, repository.ErrScreenNotFound), errors.Is(err, repository.ErrShowtimeNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "resource not found"})
	case errors.Is(err, repository.ErrShowtimeOverlap):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "showtime overlaps an existing screen schedule"})
	case errors.Is(err, repository.ErrShowtimeHasConfirmedReservations), errors.Is(err, repository.ErrShowtimeHasReservations):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "showtime has reservations"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}
