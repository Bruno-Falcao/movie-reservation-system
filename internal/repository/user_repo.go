// Package repository contains persistence operations for application entities.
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
	// ErrUserNotFound indicates that no user matches the requested identifier.
	ErrUserNotFound = errors.New("user not found")
	// ErrEmailAlreadyExists indicates that an email is already registered.
	ErrEmailAlreadyExists = errors.New("email already exists")
)

// UserStore defines the user persistence operations required by authentication.
type UserStore interface {
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	Create(ctx context.Context, user *model.User) error
}

// UserManagementStore defines the user persistence operations required by administrators.
type UserManagementStore interface {
	FindByID(ctx context.Context, id uuid.UUID) (*model.User, error)
	UpdateRole(ctx context.Context, id uuid.UUID, role model.Role) error
	List(ctx context.Context, offset, limit int) ([]model.User, int64, error)
}

// GormUserRepository persists users through GORM.
type GormUserRepository struct {
	db *gorm.DB
}

// NewGormUserRepository creates a UserStore backed by the given GORM connection.
func NewGormUserRepository(db *gorm.DB) *GormUserRepository {
	return &GormUserRepository{db: db}
}

// FindByEmail returns the user registered with email.
func (r *GormUserRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}

		return nil, fmt.Errorf("find user by email: %w", err)
	}

	return &user, nil
}

// Create stores a new user and reports email conflicts using ErrEmailAlreadyExists.
func (r *GormUserRepository) Create(ctx context.Context, user *model.User) error {
	if err := r.db.WithContext(ctx).Create(user).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrEmailAlreadyExists
		}

		return fmt.Errorf("create user: %w", err)
	}

	return nil
}

// FindByID returns a user by its UUID.
func (r *GormUserRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).First(&user, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}

		return nil, fmt.Errorf("find user by ID: %w", err)
	}

	return &user, nil
}

// UpdateRole updates a user's authorization role.
func (r *GormUserRepository) UpdateRole(ctx context.Context, id uuid.UUID, role model.Role) error {
	result := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", id).Update("role", role)
	if result.Error != nil {
		return fmt.Errorf("update user role: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrUserNotFound
	}

	return nil
}

// List returns a page of users and the total number of users.
func (r *GormUserRepository) List(ctx context.Context, offset, limit int) ([]model.User, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.User{})
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	var users []model.User
	if err := query.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}

	return users, total, nil
}
