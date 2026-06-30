package model

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

const activeReservationSeatIndexSQL = `
CREATE UNIQUE INDEX IF NOT EXISTS idx_reservation_seats_active_showtime_seat
ON reservation_seats (showtime_id, seat_id)
WHERE released_at IS NULL`

// AutoMigrate creates or updates all application tables, constraints, and indexes.
func AutoMigrate(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("auto-migrate: database is nil")
	}

	db = db.WithContext(ctx)
	if err := db.AutoMigrate(
		&User{},
		&RefreshToken{},
		&Theater{},
		&Screen{},
		&Seat{},
		&Movie{},
		&Showtime{},
		&Reservation{},
		&ReservationSeat{},
	); err != nil {
		return fmt.Errorf("auto-migrate models: %w", err)
	}

	if err := db.Exec(activeReservationSeatIndexSQL).Error; err != nil {
		return fmt.Errorf("create active reservation seat index: %w", err)
	}

	return nil
}
