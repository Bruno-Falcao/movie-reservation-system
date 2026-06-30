package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

var (
	// ErrReservationForbidden indicates that a reservation belongs to a different user.
	ErrReservationForbidden = errors.New("reservation belongs to another user")
	// ErrReservationShowtimeStarted indicates that cancellation is not allowed after a showtime begins.
	ErrReservationShowtimeStarted = errors.New("showtime has already started")
)

// ReservationPage is a paginated user reservation result.
type ReservationPage struct {
	Reservations []model.Reservation
	Total        int64
	Page         int
	Limit        int
}

// ReservationService coordinates safe booking and cancellation workflows.
type ReservationService struct {
	reservations repository.ReservationStore
	now          func() time.Time
}

// NewReservationService creates a ReservationService with its persistence dependency.
func NewReservationService(reservations repository.ReservationStore) *ReservationService {
	return &ReservationService{reservations: reservations, now: time.Now}
}

// Reserve validates the request before starting the transaction-backed booking process.
func (s *ReservationService) Reserve(ctx context.Context, userID, showtimeID uuid.UUID, seatIDs []uuid.UUID) (*model.Reservation, error) {
	if userID == uuid.Nil || showtimeID == uuid.Nil || len(seatIDs) == 0 || hasDuplicateOrNilSeatID(seatIDs) {
		return nil, ErrInvalidInput
	}

	reservation, err := s.reservations.CreateReservation(ctx, userID, showtimeID, seatIDs)
	if err != nil {
		return nil, fmt.Errorf("create reservation: %w", err)
	}

	return reservation, nil
}

// ListReservations returns only the reservations belonging to userID.
func (s *ReservationService) ListReservations(ctx context.Context, userID uuid.UUID, page, limit int) (ReservationPage, error) {
	if userID == uuid.Nil {
		return ReservationPage{}, ErrInvalidInput
	}

	offset := (page - 1) * limit
	reservations, total, err := s.reservations.ListByUser(ctx, userID, offset, limit)
	if err != nil {
		return ReservationPage{}, fmt.Errorf("list reservations: %w", err)
	}

	return ReservationPage{Reservations: reservations, Total: total, Page: page, Limit: limit}, nil
}

// CancelReservation verifies ownership and showtime timing before releasing seats.
func (s *ReservationService) CancelReservation(ctx context.Context, userID, reservationID uuid.UUID) error {
	if userID == uuid.Nil || reservationID == uuid.Nil {
		return ErrInvalidInput
	}

	reservation, err := s.reservations.FindByID(ctx, reservationID)
	if err != nil {
		return fmt.Errorf("find reservation for cancellation: %w", err)
	}
	if reservation.UserID != userID {
		return ErrReservationForbidden
	}
	if !reservation.Showtime.StartTime.After(s.now().UTC()) {
		return ErrReservationShowtimeStarted
	}
	if reservation.Status != model.ReservationStatusConfirmed {
		return repository.ErrReservationNotActive
	}

	if err := s.reservations.Cancel(ctx, reservationID, s.now().UTC()); err != nil {
		return fmt.Errorf("cancel reservation: %w", err)
	}

	return nil
}

func hasDuplicateOrNilSeatID(seatIDs []uuid.UUID) bool {
	seen := make(map[uuid.UUID]struct{}, len(seatIDs))
	for _, seatID := range seatIDs {
		if seatID == uuid.Nil {
			return true
		}
		if _, exists := seen[seatID]; exists {
			return true
		}
		seen[seatID] = struct{}{}
	}

	return false
}
