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

// ErrSessionNotFound indicates that a refresh-token session is invalid, expired, or revoked.
var ErrSessionNotFound = errors.New("refresh token session not found")

// RefreshTokenStore defines persistence operations for refresh-token sessions.
type RefreshTokenStore interface {
	CreateSession(ctx context.Context, session *model.RefreshToken) error
	FindActiveSessionByHash(ctx context.Context, tokenHash string) (*model.RefreshToken, error)
	RotateCurrentSession(ctx context.Context, currentSessionID uuid.UUID, nextSession *model.RefreshToken) error
	RevokeSession(ctx context.Context, sessionID uuid.UUID) error
}

// GormRefreshTokenRepository persists refresh-token sessions through GORM.
type GormRefreshTokenRepository struct {
	db *gorm.DB
}

// NewGormRefreshTokenRepository creates a RefreshTokenStore backed by the given GORM connection.
func NewGormRefreshTokenRepository(db *gorm.DB) *GormRefreshTokenRepository {
	return &GormRefreshTokenRepository{db: db}
}

// CreateSession stores a new active refresh-token session.
func (r *GormRefreshTokenRepository) CreateSession(ctx context.Context, session *model.RefreshToken) error {
	if err := r.db.WithContext(ctx).Create(session).Error; err != nil {
		return fmt.Errorf("create refresh token session: %w", err)
	}

	return nil
}

// FindActiveSessionByHash returns a non-revoked, non-expired session and its user.
func (r *GormRefreshTokenRepository) FindActiveSessionByHash(ctx context.Context, tokenHash string) (*model.RefreshToken, error) {
	var session model.RefreshToken
	err := r.db.WithContext(ctx).
		Preload("User").
		Where("token_hash = ? AND revoked = ? AND expires_at > ?", tokenHash, false, time.Now().UTC()).
		First(&session).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}

		return nil, fmt.Errorf("find active refresh token session: %w", err)
	}

	return &session, nil
}

// RotateCurrentSession atomically revokes the current session and creates its replacement.
func (r *GormRefreshTokenRepository) RotateCurrentSession(ctx context.Context, currentSessionID uuid.UUID, nextSession *model.RefreshToken) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.RefreshToken{}).
			Where("id = ? AND revoked = ? AND expires_at > ?", currentSessionID, false, time.Now().UTC()).
			Update("revoked", true)
		if result.Error != nil {
			return fmt.Errorf("revoke current refresh token session: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return ErrSessionNotFound
		}

		if err := tx.Create(nextSession).Error; err != nil {
			return fmt.Errorf("create rotated refresh token session: %w", err)
		}

		return nil
	})
}

// RevokeSession marks an active session as revoked.
func (r *GormRefreshTokenRepository) RevokeSession(ctx context.Context, sessionID uuid.UUID) error {
	result := r.db.WithContext(ctx).
		Model(&model.RefreshToken{}).
		Where("id = ? AND revoked = ?", sessionID, false).
		Update("revoked", true)
	if result.Error != nil {
		return fmt.Errorf("revoke refresh token session: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrSessionNotFound
	}

	return nil
}
