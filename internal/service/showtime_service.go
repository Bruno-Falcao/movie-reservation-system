package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

// ShowtimeInput contains a complete showtime schedule and ticket price.
type ShowtimeInput struct {
	MovieID     uuid.UUID
	ScreenID    uuid.UUID
	StartTime   time.Time
	EndTime     time.Time
	TicketPrice decimal.Decimal
}

// ShowtimeUpdateInput contains the mutable schedule and price fields for a showtime.
type ShowtimeUpdateInput struct {
	StartTime   time.Time
	EndTime     time.Time
	TicketPrice decimal.Decimal
}

// ShowtimeService coordinates showtime rules and availability reads.
type ShowtimeService struct {
	showtimes repository.ShowtimeStore
}

// NewShowtimeService creates a ShowtimeService with its persistence dependency.
func NewShowtimeService(showtimes repository.ShowtimeStore) *ShowtimeService {
	return &ShowtimeService{showtimes: showtimes}
}

// CreateShowtime validates, checks overlap, and stores a showtime.
func (s *ShowtimeService) CreateShowtime(ctx context.Context, input ShowtimeInput) (*model.Showtime, error) {
	if !isValidShowtime(input.MovieID, input.ScreenID, input.StartTime, input.EndTime, input.TicketPrice) {
		return nil, ErrInvalidInput
	}

	movieExists, err := s.showtimes.MovieExists(ctx, input.MovieID)
	if err != nil {
		return nil, fmt.Errorf("check showtime movie: %w", err)
	}
	if !movieExists {
		return nil, repository.ErrMovieNotFound
	}

	screenExists, err := s.showtimes.ScreenExists(ctx, input.ScreenID)
	if err != nil {
		return nil, fmt.Errorf("check showtime screen: %w", err)
	}
	if !screenExists {
		return nil, repository.ErrScreenNotFound
	}

	overlaps, err := s.showtimes.HasOverlap(ctx, input.ScreenID, uuid.Nil, input.StartTime, input.EndTime)
	if err != nil {
		return nil, fmt.Errorf("check new showtime overlap: %w", err)
	}
	if overlaps {
		return nil, repository.ErrShowtimeOverlap
	}

	showtime := &model.Showtime{
		BaseModel:   model.BaseModel{ID: uuid.New()},
		MovieID:     input.MovieID,
		ScreenID:    input.ScreenID,
		StartTime:   input.StartTime.UTC(),
		EndTime:     input.EndTime.UTC(),
		TicketPrice: input.TicketPrice,
	}
	if err := s.showtimes.Create(ctx, showtime); err != nil {
		return nil, fmt.Errorf("create showtime: %w", err)
	}

	createdShowtime, err := s.showtimes.FindByID(ctx, showtime.ID)
	if err != nil {
		return nil, fmt.Errorf("find created showtime: %w", err)
	}

	return createdShowtime, nil
}

// UpdateShowtime validates and replaces a showtime's schedule and price.
func (s *ShowtimeService) UpdateShowtime(ctx context.Context, id uuid.UUID, input ShowtimeUpdateInput) (*model.Showtime, error) {
	if id == uuid.Nil || !isValidSchedule(input.StartTime, input.EndTime, input.TicketPrice) {
		return nil, ErrInvalidInput
	}

	showtime, err := s.showtimes.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find showtime for update: %w", err)
	}

	overlaps, err := s.showtimes.HasOverlap(ctx, showtime.ScreenID, id, input.StartTime, input.EndTime)
	if err != nil {
		return nil, fmt.Errorf("check updated showtime overlap: %w", err)
	}
	if overlaps {
		return nil, repository.ErrShowtimeOverlap
	}

	showtime.StartTime = input.StartTime.UTC()
	showtime.EndTime = input.EndTime.UTC()
	showtime.TicketPrice = input.TicketPrice
	if err := s.showtimes.Update(ctx, showtime); err != nil {
		return nil, fmt.Errorf("update showtime: %w", err)
	}

	return showtime, nil
}

// DeleteShowtime removes a showtime when no reservation history references it.
func (s *ShowtimeService) DeleteShowtime(ctx context.Context, id uuid.UUID) error {
	hasReservations, err := s.showtimes.HasReservations(ctx, id)
	if err != nil {
		return fmt.Errorf("check showtime reservations: %w", err)
	}
	if hasReservations {
		return repository.ErrShowtimeHasReservations
	}

	if err := s.showtimes.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete showtime: %w", err)
	}

	return nil
}

// ListMovieShowtimes returns showtimes that start on the requested UTC date.
func (s *ShowtimeService) ListMovieShowtimes(ctx context.Context, movieID uuid.UUID, date time.Time) ([]model.Showtime, error) {
	if movieID == uuid.Nil || date.IsZero() {
		return nil, ErrInvalidInput
	}

	movieExists, err := s.showtimes.MovieExists(ctx, movieID)
	if err != nil {
		return nil, fmt.Errorf("check movie for showtimes: %w", err)
	}
	if !movieExists {
		return nil, repository.ErrMovieNotFound
	}

	showtimes, err := s.showtimes.FindByMovieAndDate(ctx, movieID, date)
	if err != nil {
		return nil, fmt.Errorf("list movie showtimes: %w", err)
	}

	return showtimes, nil
}

// GetAvailableSeats returns every seat on a showtime's screen with availability status.
func (s *ShowtimeService) GetAvailableSeats(ctx context.Context, showtimeID uuid.UUID) ([]repository.SeatAvailability, error) {
	if showtimeID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	if _, err := s.showtimes.FindByID(ctx, showtimeID); err != nil {
		return nil, fmt.Errorf("find showtime seats: %w", err)
	}

	seats, err := s.showtimes.ListSeatsWithAvailability(ctx, showtimeID)
	if err != nil {
		return nil, fmt.Errorf("list available seats: %w", err)
	}

	return seats, nil
}

func isValidShowtime(movieID, screenID uuid.UUID, startTime, endTime time.Time, ticketPrice decimal.Decimal) bool {
	return movieID != uuid.Nil && screenID != uuid.Nil && isValidSchedule(startTime, endTime, ticketPrice)
}

func isValidSchedule(startTime, endTime time.Time, ticketPrice decimal.Decimal) bool {
	return !startTime.IsZero() && !endTime.IsZero() && startTime.Before(endTime) && ticketPrice.GreaterThan(decimal.Zero)
}
