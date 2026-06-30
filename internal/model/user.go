package model

import (
	"time"

	"github.com/google/uuid"
)

// Role identifies the authorization level assigned to a user.
type Role string

const (
	// RoleUser is the standard customer role.
	RoleUser Role = "user"
	// RoleAdmin grants access to administrative operations.
	RoleAdmin Role = "admin"
)

// User is an account that can authenticate and create reservations.
type User struct {
	BaseModel
	Email         string         `gorm:"size:255;not null;uniqueIndex"`
	PasswordHash  string         `gorm:"not null"`
	Role          Role           `gorm:"type:varchar(20);not null;default:user;check:role IN ('user','admin')"`
	CreatedAt     time.Time      `gorm:"not null"`
	RefreshTokens []RefreshToken `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Reservations  []Reservation  `gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`
}

// RefreshToken is a hashed, revocable refresh token issued to a user.
type RefreshToken struct {
	BaseModel
	UserID    uuid.UUID `gorm:"type:uuid;not null;index"`
	User      User      `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	TokenHash string    `gorm:"not null;uniqueIndex"`
	ExpiresAt time.Time `gorm:"not null;index"`
	Revoked   bool      `gorm:"not null;default:false"`
}
