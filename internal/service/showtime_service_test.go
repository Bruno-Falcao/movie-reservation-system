package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

func TestShowtimeServiceCreate(t *testing.T) {
	movieID := uuid.New()
	screenID := uuid.New()
	startTime := time.Date(2026, time.June, 20, 18, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		overlap   bool
		wantError error
	}{
		{
			name: "creates non-overlapping showtime",
		},
		{
			name:      "rejects overlapping showtime",
			overlap:   true,
			wantError: repository.ErrShowtimeOverlap,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &showtimeStoreStub{movieExists: true, screenExists: true, overlap: tt.overlap}
			service := NewShowtimeService(store)

			showtime, err := service.CreateShowtime(context.Background(), ShowtimeInput{
				MovieID:     movieID,
				ScreenID:    screenID,
				StartTime:   startTime,
				EndTime:     startTime.Add(2 * time.Hour),
				TicketPrice: decimal.NewFromInt(25),
			})
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected error %v, got %v", tt.wantError, err)
				}
				if store.created {
					t.Fatal("overlapping showtime must not be created")
				}
				return
			}
			if err != nil {
				t.Fatalf("create showtime: %v", err)
			}
			if !store.created || showtime.MovieID != movieID || showtime.ScreenID != screenID {
				t.Fatalf("unexpected created showtime: %#v", showtime)
			}
			if store.excludedShowtimeID != uuid.Nil {
				t.Fatalf("new showtime must not exclude an ID, got %s", store.excludedShowtimeID)
			}
		})
	}
}

func TestShowtimeServiceUpdateExcludesCurrentShowtime(t *testing.T) {
	showtimeID := uuid.New()
	startTime := time.Date(2026, time.June, 21, 18, 0, 0, 0, time.UTC)
	store := &showtimeStoreStub{
		showtime: &model.Showtime{
			BaseModel: model.BaseModel{ID: showtimeID},
			MovieID:   uuid.New(),
			ScreenID:  uuid.New(),
		},
	}
	service := NewShowtimeService(store)

	_, err := service.UpdateShowtime(context.Background(), showtimeID, ShowtimeUpdateInput{
		StartTime:   startTime,
		EndTime:     startTime.Add(90 * time.Minute),
		TicketPrice: decimal.NewFromInt(20),
	})
	if err != nil {
		t.Fatalf("update showtime: %v", err)
	}
	if store.excludedShowtimeID != showtimeID {
		t.Fatalf("expected overlap check to exclude %s, got %s", showtimeID, store.excludedShowtimeID)
	}
}

func TestShowtimeServiceDeleteBlocksConfirmedReservations(t *testing.T) {
	store := &showtimeStoreStub{confirmedReservations: true}
	service := NewShowtimeService(store)

	err := service.DeleteShowtime(context.Background(), uuid.New())
	if !errors.Is(err, repository.ErrShowtimeHasReservations) {
		t.Fatalf("expected reservation guard, got %v", err)
	}
	if store.deleted {
		t.Fatal("showtime deletion must not be attempted with confirmed reservations")
	}
}

func TestShowtimeServiceGetAvailableSeats(t *testing.T) {
	showtimeID := uuid.New()
	store := &showtimeStoreStub{
		showtime: &model.Showtime{BaseModel: model.BaseModel{ID: showtimeID}},
		seats: []repository.SeatAvailability{
			{ID: uuid.New(), Row: "A", Number: 1, Available: true},
			{ID: uuid.New(), Row: "A", Number: 2, Available: false},
		},
	}
	service := NewShowtimeService(store)

	seats, err := service.GetAvailableSeats(context.Background(), showtimeID)
	if err != nil {
		t.Fatalf("get available seats: %v", err)
	}
	if len(seats) != 2 || !seats[0].Available || seats[1].Available {
		t.Fatalf("unexpected availability: %#v", seats)
	}
}

type showtimeStoreStub struct {
	movieExists           bool
	screenExists          bool
	overlap               bool
	confirmedReservations bool
	showtime              *model.Showtime
	seats                 []repository.SeatAvailability
	created               bool
	deleted               bool
	excludedShowtimeID    uuid.UUID
}

func (s *showtimeStoreStub) Create(_ context.Context, showtime *model.Showtime) error {
	copy := *showtime
	copy.Screen = model.Screen{BaseModel: model.BaseModel{ID: showtime.ScreenID}, Name: "Room 1"}
	s.showtime = &copy
	s.created = true
	return nil
}

func (s *showtimeStoreStub) FindByID(_ context.Context, _ uuid.UUID) (*model.Showtime, error) {
	if s.showtime == nil {
		return nil, repository.ErrShowtimeNotFound
	}

	copy := *s.showtime
	return &copy, nil
}

func (s *showtimeStoreStub) Update(_ context.Context, showtime *model.Showtime) error {
	copy := *showtime
	s.showtime = &copy
	return nil
}

func (s *showtimeStoreStub) Delete(_ context.Context, _ uuid.UUID) error {
	s.deleted = true
	return nil
}

func (s *showtimeStoreStub) MovieExists(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.movieExists, nil
}

func (s *showtimeStoreStub) ScreenExists(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.screenExists, nil
}

func (s *showtimeStoreStub) HasOverlap(_ context.Context, _ uuid.UUID, excludedShowtimeID uuid.UUID, _ time.Time, _ time.Time) (bool, error) {
	s.excludedShowtimeID = excludedShowtimeID
	return s.overlap, nil
}

func (s *showtimeStoreStub) HasReservations(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.confirmedReservations, nil
}

func (s *showtimeStoreStub) FindByMovieAndDate(_ context.Context, _ uuid.UUID, _ time.Time) ([]model.Showtime, error) {
	return nil, nil
}

func (s *showtimeStoreStub) ListSeatsWithAvailability(_ context.Context, _ uuid.UUID) ([]repository.SeatAvailability, error) {
	return s.seats, nil
}

var _ repository.ShowtimeStore = (*showtimeStoreStub)(nil)
