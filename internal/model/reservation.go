package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ReservationStatus identifies whether a reservation currently holds seats.
type ReservationStatus string

const (
	// ReservationStatusConfirmed means the reservation owns its seats.
	ReservationStatusConfirmed ReservationStatus = "confirmed"
	// ReservationStatusCancelled means the reservation no longer owns its seats.
	ReservationStatusCancelled ReservationStatus = "cancelled"
)

// Reservation groups the seats a user booked for one showtime.
type Reservation struct {
	BaseModel
	UserID           uuid.UUID         `gorm:"type:uuid;not null;index:idx_reservation_user_created,priority:1"`
	User             User              `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	ShowtimeID       uuid.UUID         `gorm:"type:uuid;not null;index"`
	Showtime         Showtime          `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	TotalPrice       decimal.Decimal   `gorm:"type:numeric(10,2);not null"`
	Status           ReservationStatus `gorm:"type:varchar(20);not null;default:confirmed;check:status IN ('confirmed','cancelled')"`
	CreatedAt        time.Time         `gorm:"not null;index:idx_reservation_user_created,priority:2"`
	ReservationSeats []ReservationSeat `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}

// ReservationSeat records a seat price snapshot and whether it has been released.
type ReservationSeat struct {
	BaseModel
	ReservationID  uuid.UUID       `gorm:"type:uuid;not null;index"`
	Reservation    Reservation     `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	ShowtimeID     uuid.UUID       `gorm:"type:uuid;not null;index"`
	Showtime       Showtime        `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	SeatID         uuid.UUID       `gorm:"type:uuid;not null;index"`
	Seat           Seat            `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	PriceAtBooking decimal.Decimal `gorm:"type:numeric(10,2);not null"`
	ReleasedAt     *time.Time      `gorm:"index"`
}
