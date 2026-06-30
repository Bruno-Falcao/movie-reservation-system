package model

import "github.com/google/uuid"

// SeatType identifies the pricing category shared by all seats in a screen.
type SeatType string

const (
	// SeatTypeVIP identifies a VIP screen.
	SeatTypeVIP SeatType = "VIP"
	// SeatTypeStandard identifies a standard screen.
	SeatTypeStandard SeatType = "Standard"
)

// Theater is a physical cinema location containing one or more screens.
type Theater struct {
	BaseModel
	Name     string   `gorm:"size:255;not null"`
	Location string   `gorm:"size:255;not null"`
	Screens  []Screen `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}

// Screen is a theater auditorium with a single seat category.
type Screen struct {
	BaseModel
	TheaterID uuid.UUID  `gorm:"type:uuid;not null;index"`
	Theater   Theater    `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	Name      string     `gorm:"size:255;not null"`
	SeatType  SeatType   `gorm:"type:varchar(20);not null;check:seat_type IN ('VIP','Standard')"`
	Seats     []Seat     `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	Showtimes []Showtime `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}

// Seat is an individually reservable chair in a screen.
type Seat struct {
	BaseModel
	ScreenID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_seat_screen_row_number,priority:1"`
	Screen   Screen    `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
	Row      string    `gorm:"size:20;not null;uniqueIndex:idx_seat_screen_row_number,priority:2"`
	Number   int       `gorm:"not null;uniqueIndex:idx_seat_screen_row_number,priority:3"`
}
