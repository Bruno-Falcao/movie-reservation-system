package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"movie-reservation-system/internal/model"
)

var (
	// ErrTheaterNotFound indicates that no theater matches the requested UUID.
	ErrTheaterNotFound = errors.New("theater not found")
	// ErrScreenNotFound indicates that no screen matches the requested UUID.
	ErrScreenNotFound = errors.New("screen not found")
	// ErrTheaterHasScreens prevents deleting a theater that still contains screens.
	ErrTheaterHasScreens = errors.New("theater has screens")
	// ErrScreenHasShowtimes prevents deleting a screen that has showtimes.
	ErrScreenHasShowtimes = errors.New("screen has showtimes")
)

// TheaterStore defines theater, screen, and seat persistence operations.
type TheaterStore interface {
	CreateTheater(ctx context.Context, theater *model.Theater) error
	FindTheaterByID(ctx context.Context, id uuid.UUID) (*model.Theater, error)
	UpdateTheater(ctx context.Context, theater *model.Theater) error
	DeleteTheater(ctx context.Context, id uuid.UUID) error
	TheaterHasScreens(ctx context.Context, id uuid.UUID) (bool, error)
	CreateScreenWithSeats(ctx context.Context, screen *model.Screen, seats []model.Seat) error
	FindScreenByID(ctx context.Context, id uuid.UUID) (*model.Screen, error)
	UpdateScreen(ctx context.Context, screen *model.Screen) error
	DeleteScreen(ctx context.Context, id uuid.UUID) error
	ScreenHasShowtimes(ctx context.Context, id uuid.UUID) (bool, error)
}

// GormTheaterRepository persists theater-related entities through GORM.
type GormTheaterRepository struct {
	db *gorm.DB
}

// NewGormTheaterRepository creates a TheaterStore backed by the given GORM connection.
func NewGormTheaterRepository(db *gorm.DB) *GormTheaterRepository {
	return &GormTheaterRepository{db: db}
}

// CreateTheater stores a new theater.
func (r *GormTheaterRepository) CreateTheater(ctx context.Context, theater *model.Theater) error {
	if err := r.db.WithContext(ctx).Create(theater).Error; err != nil {
		return fmt.Errorf("create theater: %w", err)
	}

	return nil
}

// FindTheaterByID returns a theater by UUID.
func (r *GormTheaterRepository) FindTheaterByID(ctx context.Context, id uuid.UUID) (*model.Theater, error) {
	var theater model.Theater
	if err := r.db.WithContext(ctx).First(&theater, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTheaterNotFound
		}

		return nil, fmt.Errorf("find theater by ID: %w", err)
	}

	return &theater, nil
}

// UpdateTheater updates the mutable fields of a theater.
func (r *GormTheaterRepository) UpdateTheater(ctx context.Context, theater *model.Theater) error {
	result := r.db.WithContext(ctx).Model(&model.Theater{}).Where("id = ?", theater.ID).Updates(map[string]interface{}{
		"name":     theater.Name,
		"location": theater.Location,
	})
	if result.Error != nil {
		return fmt.Errorf("update theater: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrTheaterNotFound
	}

	return nil
}

// DeleteTheater removes a theater that has no screens.
func (r *GormTheaterRepository) DeleteTheater(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&model.Theater{}, "id = ?", id)
	if result.Error != nil {
		return fmt.Errorf("delete theater: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrTheaterNotFound
	}

	return nil
}

// TheaterHasScreens reports whether a theater still contains screens.
func (r *GormTheaterRepository) TheaterHasScreens(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Screen{}).Where("theater_id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("count theater screens: %w", err)
	}

	return count > 0, nil
}

// CreateScreenWithSeats stores a screen and its generated seats atomically.
func (r *GormTheaterRepository) CreateScreenWithSeats(ctx context.Context, screen *model.Screen, seats []model.Seat) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(screen).Error; err != nil {
			return fmt.Errorf("create screen: %w", err)
		}

		if len(seats) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(&seats, 500).Error; err != nil {
			return fmt.Errorf("create screen seats: %w", err)
		}

		return nil
	})
}

// FindScreenByID returns a screen by UUID.
func (r *GormTheaterRepository) FindScreenByID(ctx context.Context, id uuid.UUID) (*model.Screen, error) {
	var screen model.Screen
	if err := r.db.WithContext(ctx).First(&screen, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrScreenNotFound
		}

		return nil, fmt.Errorf("find screen by ID: %w", err)
	}

	return &screen, nil
}

// UpdateScreen updates the mutable fields of a screen.
func (r *GormTheaterRepository) UpdateScreen(ctx context.Context, screen *model.Screen) error {
	result := r.db.WithContext(ctx).Model(&model.Screen{}).Where("id = ?", screen.ID).Updates(map[string]interface{}{
		"name":      screen.Name,
		"seat_type": screen.SeatType,
	})
	if result.Error != nil {
		return fmt.Errorf("update screen: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrScreenNotFound
	}

	return nil
}

// DeleteScreen removes a screen and its seats. Callers must first ensure it has no showtimes.
func (r *GormTheaterRepository) DeleteScreen(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("screen_id = ?", id).Delete(&model.Seat{}).Error; err != nil {
			return fmt.Errorf("delete screen seats: %w", err)
		}

		result := tx.Delete(&model.Screen{}, "id = ?", id)
		if result.Error != nil {
			return fmt.Errorf("delete screen: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return ErrScreenNotFound
		}

		return nil
	})
}

// ScreenHasShowtimes reports whether a screen has any historical, current, or future showtimes.
func (r *GormTheaterRepository) ScreenHasShowtimes(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Showtime{}).Where("screen_id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("count screen showtimes: %w", err)
	}

	return count > 0, nil
}
