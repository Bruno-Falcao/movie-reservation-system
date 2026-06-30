package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"movie-reservation-system/internal/middleware"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

func TestAuthHandlerErrors(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		service    fakeAuthService
		wantStatus int
		wantError  string
	}{
		{
			name:   "duplicate signup returns conflict",
			method: http.MethodPost,
			path:   "/signup",
			body:   `{"email":"alice@example.com","password":"password"}`,
			service: fakeAuthService{
				signupError: repository.ErrEmailAlreadyExists,
			},
			wantStatus: http.StatusConflict,
			wantError:  "email already registered",
		},
		{
			name:   "wrong login returns unauthorized",
			method: http.MethodPost,
			path:   "/login",
			body:   `{"email":"alice@example.com","password":"wrong"}`,
			service: fakeAuthService{
				loginError: service.ErrInvalidCredentials,
			},
			wantStatus: http.StatusUnauthorized,
			wantError:  "invalid credentials",
		},
		{
			name:   "invalid refresh returns unauthorized",
			method: http.MethodPost,
			path:   "/refresh",
			body:   `{"refresh_token":"invalid"}`,
			service: fakeAuthService{
				refreshError: service.ErrInvalidRefreshToken,
			},
			wantStatus: http.StatusUnauthorized,
			wantError:  "invalid refresh token",
		},
		{
			name:       "logout without access token returns unauthorized",
			method:     http.MethodPost,
			path:       "/logout",
			body:       `{"refresh_token":"token"}`,
			wantStatus: http.StatusUnauthorized,
			wantError:  "unauthorized",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := chi.NewRouter()
			NewAuthHandler(&tt.service).RegisterRoutes(router, middleware.JWTAuth("test-secret"))

			response := httptest.NewRecorder()
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, response.Code)
			}

			var body errorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if body.Error != tt.wantError {
				t.Fatalf("expected error %q, got %q", tt.wantError, body.Error)
			}
		})
	}
}

type fakeAuthService struct {
	signupError  error
	loginError   error
	refreshError error
	logoutError  error
}

func (s *fakeAuthService) Signup(_ context.Context, _, _ string) (*model.User, error) {
	if s.signupError != nil {
		return nil, s.signupError
	}

	return &model.User{}, nil
}

func (s *fakeAuthService) Login(_ context.Context, _, _ string) (service.Tokens, error) {
	if s.loginError != nil {
		return service.Tokens{}, s.loginError
	}

	return service.Tokens{}, nil
}

func (s *fakeAuthService) Refresh(_ context.Context, _ string) (service.Tokens, error) {
	if s.refreshError != nil {
		return service.Tokens{}, s.refreshError
	}

	return service.Tokens{}, nil
}

func (s *fakeAuthService) Logout(_ context.Context, _ uuid.UUID, _ string) error {
	return s.logoutError
}

var _ AuthenticationService = (*fakeAuthService)(nil)
