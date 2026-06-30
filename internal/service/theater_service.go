package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

const (
	maxSeatRows    = 100
	maxSeatsPerRow = 100
)

// TheaterInput contains the mutable theater fields.
type TheaterInput struct {
	Name     string
	Location string
}

// ScreenInput contains a full screen representation and its initial seat grid.
type ScreenInput struct {
	Name        string
	SeatType    string
	Rows        []string
	SeatsPerRow int
}

// TheaterService coordinates theater, screen, and seat business rules.
type TheaterService struct {
	theaters repository.TheaterStore
}

// NewTheaterService creates a TheaterService with its persistence dependency.
func NewTheaterService(theaters repository.TheaterStore) *TheaterService {
	return &TheaterService{theaters: theaters}
}

// CreateTheater validates and stores a theater.
func (s *TheaterService) CreateTheater(ctx context.Context, input TheaterInput) (*model.Theater, error) {
	theater, err := theaterFromInput(input)
	if err != nil {
		return nil, err
	}
	if err := s.theaters.CreateTheater(ctx, theater); err != nil {
		return nil, fmt.Errorf("create theater: %w", err)
	}

	return theater, nil
}

// UpdateTheater replaces a theater's mutable fields.
func (s *TheaterService) UpdateTheater(ctx context.Context, id uuid.UUID, input TheaterInput) (*model.Theater, error) {
	theater, err := theaterFromInput(input)
	if err != nil {
		return nil, err
	}
	theater.ID = id
	if err := s.theaters.UpdateTheater(ctx, theater); err != nil {
		return nil, fmt.Errorf("update theater: %w", err)
	}

	return theater, nil
}

// DeleteTheater removes a theater only when it contains no screens.
func (s *TheaterService) DeleteTheater(ctx context.Context, id uuid.UUID) error {
	hasScreens, err := s.theaters.TheaterHasScreens(ctx, id)
	if err != nil {
		return fmt.Errorf("check theater screens: %w", err)
	}
	if hasScreens {
		return repository.ErrTheaterHasScreens
	}

	if err := s.theaters.DeleteTheater(ctx, id); err != nil {
		return fmt.Errorf("delete theater: %w", err)
	}

	return nil
}

// CreateScreen creates a screen and generates its seats from the requested grid.
func (s *TheaterService) CreateScreen(ctx context.Context, theaterID uuid.UUID, input ScreenInput) (*model.Screen, int, error) {
	if _, err := s.theaters.FindTheaterByID(ctx, theaterID); err != nil {
		return nil, 0, fmt.Errorf("find theater for screen: %w", err)
	}

	screen, rows, err := screenFromInput(theaterID, input, true)
	if err != nil {
		return nil, 0, err
	}

	seats := make([]model.Seat, 0, len(rows)*input.SeatsPerRow)
	for _, row := range rows {
		for number := 1; number <= input.SeatsPerRow; number++ {
			seats = append(seats, model.Seat{
				BaseModel: model.BaseModel{ID: uuid.New()},
				ScreenID:  screen.ID,
				Row:       row,
				Number:    number,
			})
		}
	}

	if err := s.theaters.CreateScreenWithSeats(ctx, screen, seats); err != nil {
		return nil, 0, fmt.Errorf("create screen with seats: %w", err)
	}

	return screen, len(seats), nil
}

// UpdateScreen replaces the mutable fields of a screen. Seat grids cannot be changed after creation.
func (s *TheaterService) UpdateScreen(ctx context.Context, id uuid.UUID, input ScreenInput) (*model.Screen, error) {
	screen, _, err := screenFromInput(uuid.Nil, input, false)
	if err != nil {
		return nil, err
	}
	screen.ID = id
	if err := s.theaters.UpdateScreen(ctx, screen); err != nil {
		return nil, fmt.Errorf("update screen: %w", err)
	}

	return screen, nil
}

// DeleteScreen removes a screen only when it has no showtime history.
func (s *TheaterService) DeleteScreen(ctx context.Context, id uuid.UUID) error {
	hasShowtimes, err := s.theaters.ScreenHasShowtimes(ctx, id)
	if err != nil {
		return fmt.Errorf("check screen showtimes: %w", err)
	}
	if hasShowtimes {
		return repository.ErrScreenHasShowtimes
	}

	if err := s.theaters.DeleteScreen(ctx, id); err != nil {
		return fmt.Errorf("delete screen: %w", err)
	}

	return nil
}

func theaterFromInput(input TheaterInput) (*model.Theater, error) {
	name := strings.TrimSpace(input.Name)
	location := strings.TrimSpace(input.Location)
	if name == "" || location == "" {
		return nil, ErrInvalidInput
	}

	return &model.Theater{Name: name, Location: location}, nil
}

func screenFromInput(theaterID uuid.UUID, input ScreenInput, requireGrid bool) (*model.Screen, []string, error) {
	name := strings.TrimSpace(input.Name)
	seatType, ok := normalizeSeatType(input.SeatType)
	if name == "" || !ok {
		return nil, nil, ErrInvalidInput
	}

	rows := make([]string, 0, len(input.Rows))
	if requireGrid {
		if input.SeatsPerRow < 1 || input.SeatsPerRow > maxSeatsPerRow || len(input.Rows) < 1 || len(input.Rows) > maxSeatRows {
			return nil, nil, ErrInvalidInput
		}

		seenRows := make(map[string]struct{}, len(input.Rows))
		for _, rawRow := range input.Rows {
			row := strings.ToUpper(strings.TrimSpace(rawRow))
			if row == "" || len(row) > 20 {
				return nil, nil, ErrInvalidInput
			}
			if _, exists := seenRows[row]; exists {
				return nil, nil, ErrInvalidInput
			}
			seenRows[row] = struct{}{}
			rows = append(rows, row)
		}
	}

	return &model.Screen{
		BaseModel: model.BaseModel{ID: uuid.New()},
		TheaterID: theaterID,
		Name:      name,
		SeatType:  seatType,
	}, rows, nil
}

func normalizeSeatType(value string) (model.SeatType, bool) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case string(model.SeatTypeVIP):
		return model.SeatTypeVIP, true
	case strings.ToUpper(string(model.SeatTypeStandard)):
		return model.SeatTypeStandard, true
	default:
		return "", false
	}
}
