package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

func TestTheaterServiceCreateScreen(t *testing.T) {
	theaterID := uuid.New()
	tests := []struct {
		name          string
		input         ScreenInput
		wantSeatCount int
		wantSeatType  model.SeatType
		wantError     error
	}{
		{
			name: "generates normalized seat grid",
			input: ScreenInput{
				Name:        "Room 1",
				SeatType:    "vip",
				Rows:        []string{"a", "B"},
				SeatsPerRow: 3,
			},
			wantSeatCount: 6,
			wantSeatType:  model.SeatTypeVIP,
		},
		{
			name: "accepts standard seat type without case sensitivity",
			input: ScreenInput{
				Name:        "Room 2",
				SeatType:    "Standard",
				Rows:        []string{"A"},
				SeatsPerRow: 2,
			},
			wantSeatCount: 2,
			wantSeatType:  model.SeatTypeStandard,
		},
		{
			name: "rejects duplicate rows",
			input: ScreenInput{
				Name:        "Room 1",
				SeatType:    "VIP",
				Rows:        []string{"A", "a"},
				SeatsPerRow: 3,
			},
			wantError: ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &theaterStoreStub{theater: &model.Theater{BaseModel: model.BaseModel{ID: theaterID}}}
			service := NewTheaterService(store)

			screen, seatCount, err := service.CreateScreen(context.Background(), theaterID, tt.input)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected error %v, got %v", tt.wantError, err)
				}
				if store.createdScreen != nil {
					t.Fatal("invalid input must not create a screen")
				}
				return
			}
			if err != nil {
				t.Fatalf("create screen: %v", err)
			}
			if screen.SeatType != tt.wantSeatType || seatCount != tt.wantSeatCount {
				t.Fatalf("expected %s screen with %d seats, got type=%s seats=%d", tt.wantSeatType, tt.wantSeatCount, screen.SeatType, seatCount)
			}
			if len(store.createdSeats) != tt.wantSeatCount {
				t.Fatalf("expected %d stored seats, got %d", tt.wantSeatCount, len(store.createdSeats))
			}
			if store.createdSeats[0].Row != "A" || store.createdSeats[0].Number != 1 {
				t.Fatalf("unexpected generated seats: %#v", store.createdSeats)
			}
			if len(store.createdSeats) > 3 && (store.createdSeats[3].Row != "B" || store.createdSeats[3].Number != 1) {
				t.Fatalf("unexpected generated seats: %#v", store.createdSeats)
			}
			for _, seat := range store.createdSeats {
				if seat.ID == uuid.Nil || seat.ScreenID != screen.ID {
					t.Fatalf("seat must have UUID and screen ID: %#v", seat)
				}
			}
		})
	}
}

func TestTheaterServiceDeleteScreenBlocksShowtimeHistory(t *testing.T) {
	store := &theaterStoreStub{screenHasShowtimes: true}
	service := NewTheaterService(store)

	err := service.DeleteScreen(context.Background(), uuid.New())
	if !errors.Is(err, repository.ErrScreenHasShowtimes) {
		t.Fatalf("expected screen showtime guard, got %v", err)
	}
	if store.deleteScreenCalled {
		t.Fatal("screen deletion must not be attempted when showtimes exist")
	}
}

type theaterStoreStub struct {
	theater            *model.Theater
	createdScreen      *model.Screen
	createdSeats       []model.Seat
	screenHasShowtimes bool
	deleteScreenCalled bool
}

func (s *theaterStoreStub) CreateTheater(_ context.Context, _ *model.Theater) error { return nil }

func (s *theaterStoreStub) FindTheaterByID(_ context.Context, _ uuid.UUID) (*model.Theater, error) {
	if s.theater == nil {
		return nil, repository.ErrTheaterNotFound
	}

	return s.theater, nil
}

func (s *theaterStoreStub) UpdateTheater(_ context.Context, _ *model.Theater) error { return nil }

func (s *theaterStoreStub) DeleteTheater(_ context.Context, _ uuid.UUID) error { return nil }

func (s *theaterStoreStub) TheaterHasScreens(_ context.Context, _ uuid.UUID) (bool, error) {
	return false, nil
}

func (s *theaterStoreStub) CreateScreenWithSeats(_ context.Context, screen *model.Screen, seats []model.Seat) error {
	screenCopy := *screen
	s.createdScreen = &screenCopy
	s.createdSeats = append([]model.Seat(nil), seats...)
	return nil
}

func (s *theaterStoreStub) FindScreenByID(_ context.Context, _ uuid.UUID) (*model.Screen, error) {
	return nil, repository.ErrScreenNotFound
}

func (s *theaterStoreStub) UpdateScreen(_ context.Context, _ *model.Screen) error { return nil }

func (s *theaterStoreStub) DeleteScreen(_ context.Context, _ uuid.UUID) error {
	s.deleteScreenCalled = true
	return nil
}

func (s *theaterStoreStub) ScreenHasShowtimes(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.screenHasShowtimes, nil
}

var _ repository.TheaterStore = (*theaterStoreStub)(nil)
