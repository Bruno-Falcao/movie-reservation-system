package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

// UserPage is a paginated administrative user result.
type UserPage struct {
	Users []model.User
	Total int64
	Page  int
	Limit int
}

// AdminUserService coordinates administrative user operations.
type AdminUserService struct {
	users repository.UserManagementStore
}

// NewAdminUserService creates an AdminUserService with its persistence dependency.
func NewAdminUserService(users repository.UserManagementStore) *AdminUserService {
	return &AdminUserService{users: users}
}

// ListUsers returns a paginated list of users without authentication secrets.
func (s *AdminUserService) ListUsers(ctx context.Context, page, limit int) (UserPage, error) {
	offset := (page - 1) * limit
	users, total, err := s.users.List(ctx, offset, limit)
	if err != nil {
		return UserPage{}, fmt.Errorf("list users: %w", err)
	}

	return UserPage{Users: users, Total: total, Page: page, Limit: limit}, nil
}

// PromoteUser grants the admin role to a user.
func (s *AdminUserService) PromoteUser(ctx context.Context, id uuid.UUID) (*model.User, error) {
	user, err := s.users.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find user for promotion: %w", err)
	}
	if err := s.users.UpdateRole(ctx, id, model.RoleAdmin); err != nil {
		return nil, fmt.Errorf("promote user: %w", err)
	}

	user.Role = model.RoleAdmin
	return user, nil
}
