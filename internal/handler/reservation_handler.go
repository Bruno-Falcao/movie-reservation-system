package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"movie-reservation-system/internal/dto"
	"movie-reservation-system/internal/middleware"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

// ReservationManagementService defines reservation operations exposed through HTTP.
type ReservationManagementService interface {
	Reserve(ctx context.Context, userID, showtimeID uuid.UUID, seatIDs []uuid.UUID) (*model.Reservation, error)
	ListReservations(ctx context.Context, userID uuid.UUID, page, limit int) (service.ReservationPage, error)
	CancelReservation(ctx context.Context, userID, reservationID uuid.UUID) error
}

// ReservationHandler handles authenticated seat reservation endpoints.
type ReservationHandler struct {
	reservations ReservationManagementService
}

// NewReservationHandler creates a ReservationHandler with its service dependency.
func NewReservationHandler(reservations ReservationManagementService) *ReservationHandler {
	return &ReservationHandler{reservations: reservations}
}

// RegisterUserRoutes mounts authenticated reservation routes on the supplied router.
func (h *ReservationHandler) RegisterUserRoutes(router chi.Router) {
	router.Post("/reservations", h.createReservation)
	router.Get("/reservations", h.listReservations)
	router.Delete("/reservations/{reservationID}", h.cancelReservation)
}

func (h *ReservationHandler) createReservation(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}
	var request createReservationRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	showtimeID, err := uuid.Parse(request.ShowtimeID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid showtime ID"})
		return
	}
	seatIDs, err := parseUUIDs(request.SeatIDs)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid seat ID"})
		return
	}

	reservation, err := h.reservations.Reserve(r.Context(), userID, showtimeID, seatIDs)
	if err != nil {
		writeReservationError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, reservationResponseFromModel(reservation))
}

func (h *ReservationHandler) listReservations(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}
	pagination := dto.ParsePagination(r)

	page, err := h.reservations.ListReservations(r.Context(), userID, pagination.Page, pagination.Limit)
	if err != nil {
		writeReservationError(w, err)
		return
	}

	reservations := make([]reservationResponse, 0, len(page.Reservations))
	for _, reservation := range page.Reservations {
		reservations = append(reservations, reservationResponseFromModel(&reservation))
	}
	writeJSON(w, http.StatusOK, reservationListResponse{
		Data:  reservations,
		Page:  page.Page,
		Limit: page.Limit,
		Total: page.Total,
	})
}

func (h *ReservationHandler) cancelReservation(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}
	reservationID, ok := parseUUIDParam(w, r, "reservationID")
	if !ok {
		return
	}

	if err := h.reservations.CancelReservation(r.Context(), userID, reservationID); err != nil {
		writeReservationError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type createReservationRequest struct {
	ShowtimeID string   `json:"showtime_id"`
	SeatIDs    []string `json:"seat_ids"`
}

type reservationResponse struct {
	ID         string                    `json:"id"`
	ShowtimeID string                    `json:"showtime_id"`
	TotalPrice decimal.Decimal           `json:"total_price"`
	Status     model.ReservationStatus   `json:"status"`
	CreatedAt  time.Time                 `json:"created_at"`
	Seats      []reservationSeatResponse `json:"seats"`
}

type reservationSeatResponse struct {
	SeatID         string          `json:"seat_id"`
	Row            string          `json:"row"`
	Number         int             `json:"number"`
	PriceAtBooking decimal.Decimal `json:"price_at_booking"`
	ReleasedAt     *time.Time      `json:"released_at,omitempty"`
}

type reservationListResponse struct {
	Data  []reservationResponse `json:"data"`
	Page  int                   `json:"page"`
	Limit int                   `json:"limit"`
	Total int64                 `json:"total"`
}

func reservationResponseFromModel(reservation *model.Reservation) reservationResponse {
	seats := make([]reservationSeatResponse, 0, len(reservation.ReservationSeats))
	for _, reservationSeat := range reservation.ReservationSeats {
		seats = append(seats, reservationSeatResponse{
			SeatID:         reservationSeat.SeatID.String(),
			Row:            reservationSeat.Seat.Row,
			Number:         reservationSeat.Seat.Number,
			PriceAtBooking: reservationSeat.PriceAtBooking,
			ReleasedAt:     reservationSeat.ReleasedAt,
		})
	}

	return reservationResponse{
		ID:         reservation.ID.String(),
		ShowtimeID: reservation.ShowtimeID.String(),
		TotalPrice: reservation.TotalPrice,
		Status:     reservation.Status,
		CreatedAt:  reservation.CreatedAt,
		Seats:      seats,
	}
}

func authenticatedUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	claims, ok := middleware.GetUserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
		return uuid.Nil, false
	}

	return claims.UserID, true
}

func parseUUIDs(values []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	return ids, nil
}

func writeReservationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput), errors.Is(err, repository.ErrSeatsNotInShowtimeScreen),
		errors.Is(err, service.ErrReservationShowtimeStarted), errors.Is(err, repository.ErrReservationNotActive):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "reservation request cannot be processed"})
	case errors.Is(err, repository.ErrSeatsUnavailable):
		writeJSON(w, http.StatusConflict, errorResponse{Error: "one or more seats are unavailable"})
	case errors.Is(err, service.ErrReservationForbidden):
		writeJSON(w, http.StatusForbidden, errorResponse{Error: "reservation belongs to another user"})
	case errors.Is(err, repository.ErrReservationNotFound), errors.Is(err, repository.ErrShowtimeNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "resource not found"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}
