// Package handler contains HTTP handlers and request/response mapping.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"movie-reservation-system/internal/middleware"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

const maxAuthRequestBodySize = 1 << 20

// AuthHandler handles signup, login, refresh, and logout requests.
type AuthHandler struct {
	authService AuthenticationService
}

// AuthenticationService defines the auth operations exposed through HTTP.
type AuthenticationService interface {
	Signup(ctx context.Context, email, password string) (*model.User, error)
	Login(ctx context.Context, email, password string) (service.Tokens, error)
	Refresh(ctx context.Context, rawRefreshToken string) (service.Tokens, error)
	Logout(ctx context.Context, userID uuid.UUID, rawRefreshToken string) error
}

// NewAuthHandler creates an AuthHandler for the supplied service.
func NewAuthHandler(authService AuthenticationService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

// RegisterRoutes mounts authentication endpoints on router.
func (h *AuthHandler) RegisterRoutes(router chi.Router, authMiddleware func(http.Handler) http.Handler) {
	router.Post("/signup", h.signup)
	router.Post("/login", h.login)
	router.Post("/refresh", h.refresh)
	router.With(authMiddleware).Post("/logout", h.logout)
}

func (h *AuthHandler) signup(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	user, err := h.authService.Signup(r.Context(), request.Email, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "email and password are required"})
		case errors.Is(err, repository.ErrEmailAlreadyExists):
			writeJSON(w, http.StatusConflict, errorResponse{Error: "email already registered"})
		default:
			log.Printf("signup failed: %v", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		}
		return
	}

	writeJSON(w, http.StatusCreated, userResponseFromModel(user))
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	tokens, err := h.authService.Login(r.Context(), request.Email, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid credentials"})
		case errors.Is(err, service.ErrInvalidInput):
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "email and password are required"})
		default:
			log.Printf("login failed: %v", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		}
		return
	}

	writeJSON(w, http.StatusOK, tokenResponseFromService(tokens))
}

func (h *AuthHandler) refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshTokenRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	tokens, err := h.authService.Refresh(r.Context(), request.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidRefreshToken):
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid refresh token"})
		default:
			log.Printf("refresh failed: %v", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		}
		return
	}

	writeJSON(w, http.StatusOK, tokenResponseFromService(tokens))
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	var request refreshTokenRequest
	if err := decodeJSON(w, r, &request); err != nil {
		return
	}

	claims, ok := middleware.GetUserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
		return
	}

	if err := h.authService.Logout(r.Context(), claims.UserID, request.RefreshToken); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidRefreshToken):
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid refresh token"})
		default:
			log.Printf("logout failed: %v", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type userResponse struct {
	ID        string     `json:"id"`
	Email     string     `json:"email"`
	Role      model.Role `json:"role"`
	CreatedAt time.Time  `json:"created_at"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target interface{}) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthRequestBodySize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return err
	}
	var extraValue interface{}
	if err := decoder.Decode(&extraValue); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return errors.New("request body contains multiple JSON values")
	}

	return nil
}

func tokenResponseFromService(tokens service.Tokens) tokenResponse {
	return tokenResponse{AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken}
}

func userResponseFromModel(user *model.User) userResponse {
	return userResponse{
		ID:        user.ID.String(),
		Email:     user.Email,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	}
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
