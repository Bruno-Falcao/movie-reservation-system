package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"movie-reservation-system/internal/model"
)

var (
	// ErrShowtimeNotFound indicates that no showtime matches the requested UUID.
	ErrShowtimeNotFound = errors.New("showtime not found")
	// ErrShowtimeOverlap indicates that a screen already has a conflicting showtime.
	ErrShowtimeOverlap = errors.New("showtime overlaps an existing screen schedule")
	// ErrShowtimeHasConfirmedReservations prevents deleting a booked showtime.
	ErrShowtimeHasConfirmedReservations = errors.New("showtime has confirmed reservations")
	// ErrShowtimeHasReservations prevents deleting a showtime with preserved reservation history.
	ErrShowtimeHasReservations = errors.New("showtime has reservations")
)

// SeatAvailability contains a seat and whether it is currently unreserved for a showtime.
type SeatAvailability struct {
	ID        uuid.UUID
	ScreenID  uuid.UUID
	Row       string
	Number    int
	Available bool
}

// ShowtimeStore defines showtime persistence operations.
type ShowtimeStore interface {
	Create(ctx context.Context, showtime *model.Showtime) error
	FindByID(ctx context.Context, id uuid.UUID) (*model.Showtime, error)
	Update(ctx context.Context, showtime *model.Showtime) error
	Delete(ctx context.Context, id uuid.UUID) error
	MovieExists(ctx context.Context, id uuid.UUID) (bool, error)
	ScreenExists(ctx context.Context, id uuid.UUID) (bool, error)
	HasOverlap(ctx context.Context, screenID, excludedShowtimeID uuid.UUID, startTime, endTime time.Time) (bool, error)
	HasReservations(ctx context.Context, showtimeID uuid.UUID) (bool, error)
	FindByMovieAndDate(ctx context.Context, movieID uuid.UUID, date time.Time) ([]model.Showtime, error)
	ListSeatsWithAvailability(ctx context.Context, showtimeID uuid.UUID) ([]SeatAvailability, error)
}

// GormShowtimeRepository persists showtimes through GORM.
type GormShowtimeRepository struct {
	db *gorm.DB
}

// NewGormShowtimeRepository creates a ShowtimeStore backed by the given GORM connection.
func NewGormShowtimeRepository(db *gorm.DB) *GormShowtimeRepository {
	return &GormShowtimeRepository{db: db}
}

// Create stores a new showtime.
func (r *GormShowtimeRepository) Create(ctx context.Context, showtime *model.Showtime) error {
	if err := r.db.WithContext(ctx).Create(showtime).Error; err != nil {
		return fmt.Errorf("create showtime: %w", err)
	}

	return nil
}

// FindByID returns a showtime with its screen details.
func (r *GormShowtimeRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.Showtime, error) {
	var showtime model.Showtime
	err := r.db.WithContext(ctx).Preload("Screen").First(&showtime, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrShowtimeNotFound
		}

		return nil, fmt.Errorf("find showtime by ID: %w", err)
	}

	return &showtime, nil
}

// Update replaces a showtime's schedule and ticket price.
func (r *GormShowtimeRepository) Update(ctx context.Context, showtime *model.Showtime) error {
	result := r.db.WithContext(ctx).Model(&model.Showtime{}).Where("id = ?", showtime.ID).Updates(map[string]interface{}{
		"start_time":   showtime.StartTime,
		"end_time":     showtime.EndTime,
		"ticket_price": showtime.TicketPrice,
	})
	if result.Error != nil {
		return fmt.Errorf("update showtime: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrShowtimeNotFound
	}

	return nil
}

// Delete removes an unbooked showtime.
func (r *GormShowtimeRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&model.Showtime{}, "id = ?", id)
	if result.Error != nil {
		return fmt.Errorf("delete showtime: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrShowtimeNotFound
	}

	return nil
}

// MovieExists reports whether a movie UUID exists.
func (r *GormShowtimeRepository) MovieExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Movie{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("check movie: %w", err)
	}

	return count > 0, nil
}

// ScreenExists reports whether a screen UUID exists.
func (r *GormShowtimeRepository) ScreenExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Screen{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("check screen: %w", err)
	}

	return count > 0, nil
}

// HasOverlap checks whether a screen has a conflicting time range, excluding one showtime when updating.
func (r *GormShowtimeRepository) HasOverlap(
	ctx context.Context,
	screenID, excludedShowtimeID uuid.UUID,
	startTime, endTime time.Time,
) (bool, error) {
	query := r.db.WithContext(ctx).Model(&model.Showtime{}).
		Where("screen_id = ? AND start_time < ? AND end_time > ?", screenID, endTime, startTime)
	if excludedShowtimeID != uuid.Nil {
		query = query.Where("id <> ?", excludedShowtimeID)
	}

	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, fmt.Errorf("check showtime overlap: %w", err)
	}

	return count > 0, nil
}

// HasReservations reports whether a showtime is referenced by preserved reservation history.
func (r *GormShowtimeRepository) HasReservations(ctx context.Context, showtimeID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Reservation{}).
		Where("showtime_id = ?", showtimeID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("check showtime reservations: %w", err)
	}

	return count > 0, nil
}

// FindByMovieAndDate returns showtimes that start on a UTC calendar date.
func (r *GormShowtimeRepository) FindByMovieAndDate(ctx context.Context, movieID uuid.UUID, date time.Time) ([]model.Showtime, error) {
	dateStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	dateEnd := dateStart.AddDate(0, 0, 1)

	var showtimes []model.Showtime
	err := r.db.WithContext(ctx).Preload("Screen").
		Where("movie_id = ? AND start_time >= ? AND start_time < ?", movieID, dateStart, dateEnd).
		Order("start_time ASC, id ASC").Find(&showtimes).Error
	if err != nil {
		return nil, fmt.Errorf("find movie showtimes by date: %w", err)
	}

	return showtimes, nil
}

// ListSeatsWithAvailability returns all screen seats annotated by their reservation state.
func (r *GormShowtimeRepository) ListSeatsWithAvailability(ctx context.Context, showtimeID uuid.UUID) ([]SeatAvailability, error) {
	const query = `
SELECT s.id, s.screen_id, s.row, s.number,
       NOT EXISTS (
           SELECT 1
           FROM reservation_seats rs
           WHERE rs.showtime_id = ?
             AND rs.seat_id = s.id
             AND rs.released_at IS NULL
       ) AS available
FROM seats s
JOIN showtimes st ON st.screen_id = s.screen_id
WHERE st.id = ?
ORDER BY s.row ASC, s.number ASC`

	var seats []SeatAvailability
	if err := r.db.WithContext(ctx).Raw(query, showtimeID, showtimeID).Scan(&seats).Error; err != nil {
		return nil, fmt.Errorf("list seat availability: %w", err)
	}

	return seats, nil
}
