package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Showtime schedules a movie on a screen for a fixed time range.
type Showtime struct {
	BaseModel
	MovieID      uuid.UUID       `gorm:"type:uuid;not null;index"`
	Movie        Movie           `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	ScreenID     uuid.UUID       `gorm:"type:uuid;not null;index:idx_showtime_screen_time,priority:1"`
	Screen       Screen          `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	StartTime    time.Time       `gorm:"not null;index:idx_showtime_screen_time,priority:2"`
	EndTime      time.Time       `gorm:"not null;index:idx_showtime_screen_time,priority:3"`
	TicketPrice  decimal.Decimal `gorm:"type:numeric(10,2);not null"`
	Reservations []Reservation   `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}
