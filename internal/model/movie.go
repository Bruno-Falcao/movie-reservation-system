package model

// Movie is a film that can be scheduled for one or more showtimes.
type Movie struct {
	BaseModel
	Title       string     `gorm:"size:255;not null"`
	Description string     `gorm:"type:text;not null"`
	PosterURL   string     `gorm:"size:2048"`
	Genres      []string   `gorm:"type:jsonb;serializer:json"`
	Showtimes   []Showtime `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}
