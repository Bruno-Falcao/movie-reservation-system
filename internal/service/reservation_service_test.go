package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

func TestReservationServiceReserveRejectsInvalidSeatRequestsBeforeRepositoryAccess(t *testing.T) {
	userID := uuid.New()
	showtimeID := uuid.New()
	seatID := uuid.New()
	tests := []struct {
		name    string
		seatIDs []uuid.UUID
	}{
		{
			name:    "duplicate seat IDs",
			seatIDs: []uuid.UUID{seatID, seatID},
		},
		{
			name:    "nil seat ID",
			seatIDs: []uuid.UUID{uuid.Nil},
		},
		{
			name:    "empty seat list",
			seatIDs: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &reservationStoreStub{}
			service := NewReservationService(store)

			_, err := service.Reserve(context.Background(), userID, showtimeID, tt.seatIDs)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input error, got %v", err)
			}
			if store.createCalled {
				t.Fatal("invalid reservation request must not access the repository")
			}
		})
	}
}

func TestReservationServiceCancelAuthorizationAndTiming(t *testing.T) {
	now := time.Date(2026, time.June, 20, 12, 0, 0, 0, time.UTC)
	ownerID := uuid.New()
	otherUserID := uuid.New()
	reservationID := uuid.New()
	tests := []struct {
		name        string
		userID      uuid.UUID
		reservation model.Reservation
		wantError   error
		wantCancel  bool
	}{
		{
			name:   "rejects another users reservation",
			userID: otherUserID,
			reservation: model.Reservation{
				BaseModel: model.BaseModel{ID: reservationID},
				UserID:    ownerID,
				Status:    model.ReservationStatusConfirmed,
				Showtime:  model.Showtime{StartTime: now.Add(time.Hour)},
			},
			wantError: ErrReservationForbidden,
		},
		{
			name:   "rejects a started showtime",
			userID: ownerID,
			reservation: model.Reservation{
				BaseModel: model.BaseModel{ID: reservationID},
				UserID:    ownerID,
				Status:    model.ReservationStatusConfirmed,
				Showtime:  model.Showtime{StartTime: now},
			},
			wantError: ErrReservationShowtimeStarted,
		},
		{
			name:   "rejects an already cancelled reservation",
			userID: ownerID,
			reservation: model.Reservation{
				BaseModel: model.BaseModel{ID: reservationID},
				UserID:    ownerID,
				Status:    model.ReservationStatusCancelled,
				Showtime:  model.Showtime{StartTime: now.Add(time.Hour)},
			},
			wantError: repository.ErrReservationNotActive,
		},
		{
			name:   "cancels an owners upcoming reservation",
			userID: ownerID,
			reservation: model.Reservation{
				BaseModel: model.BaseModel{ID: reservationID},
				UserID:    ownerID,
				Status:    model.ReservationStatusConfirmed,
				Showtime:  model.Showtime{StartTime: now.Add(time.Hour)},
			},
			wantCancel: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &reservationStoreStub{reservation: &tt.reservation}
			service := NewReservationService(store)
			service.now = func() time.Time { return now }

			err := service.CancelReservation(context.Background(), tt.userID, reservationID)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected error %v, got %v", tt.wantError, err)
				}
			} else if err != nil {
				t.Fatalf("cancel reservation: %v", err)
			}
			if store.cancelCalled != tt.wantCancel {
				t.Fatalf("expected cancel call %t, got %t", tt.wantCancel, store.cancelCalled)
			}
		})
	}
}

type reservationStoreStub struct {
	reservation  *model.Reservation
	createCalled bool
	cancelCalled bool
}

func (s *reservationStoreStub) CreateReservation(_ context.Context, _, _ uuid.UUID, _ []uuid.UUID) (*model.Reservation, error) {
	s.createCalled = true
	return s.reservation, nil
}

func (s *reservationStoreStub) ListByUser(_ context.Context, _ uuid.UUID, _, _ int) ([]model.Reservation, int64, error) {
	return nil, 0, nil
}

func (s *reservationStoreStub) FindByID(_ context.Context, _ uuid.UUID) (*model.Reservation, error) {
	if s.reservation == nil {
		return nil, repository.ErrReservationNotFound
	}

	return s.reservation, nil
}

func (s *reservationStoreStub) Cancel(_ context.Context, _ uuid.UUID, _ time.Time) error {
	s.cancelCalled = true
	return nil
}

var _ repository.ReservationStore = (*reservationStoreStub)(nil)
