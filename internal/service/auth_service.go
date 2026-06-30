// Package service contains the application's business logic.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

const refreshTokenSize = 32

var (
	// ErrInvalidInput indicates malformed or incomplete auth input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrInvalidCredentials prevents distinguishing unknown emails from wrong passwords.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidRefreshToken indicates a refresh token cannot be used.
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

// Tokens contains a signed access token and its paired opaque refresh token.
type Tokens struct {
	AccessToken  string
	RefreshToken string
}

// AuthService coordinates credential verification and token-session lifecycle.
type AuthService struct {
	users           repository.UserStore
	refreshTokens   repository.RefreshTokenStore
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

// NewAuthService constructs the authentication service with its persistence dependencies.
func NewAuthService(
	users repository.UserStore,
	refreshTokens repository.RefreshTokenStore,
	jwtSecret string,
	accessTokenTTL time.Duration,
	refreshTokenTTL time.Duration,
) *AuthService {
	return &AuthService{
		users:           users,
		refreshTokens:   refreshTokens,
		jwtSecret:       []byte(jwtSecret),
		accessTokenTTL:  accessTokenTTL,
		refreshTokenTTL: refreshTokenTTL,
	}
}

// Signup creates a standard user with a bcrypt password hash.
func (s *AuthService) Signup(ctx context.Context, email, password string) (*model.User, error) {
	email = normalizeEmail(email)
	if email == "" || password == "" {
		return nil, ErrInvalidInput
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &model.User{
		Email:        email,
		PasswordHash: string(passwordHash),
		Role:         model.RoleUser,
	}
	if err := s.users.Create(ctx, user); err != nil {
		if errors.Is(err, repository.ErrEmailAlreadyExists) {
			return nil, repository.ErrEmailAlreadyExists
		}

		return nil, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

// Login verifies credentials and creates a new refresh-token session.
func (s *AuthService) Login(ctx context.Context, email, password string) (Tokens, error) {
	email = normalizeEmail(email)
	if email == "" || password == "" {
		return Tokens{}, ErrInvalidInput
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return Tokens{}, ErrInvalidCredentials
		}

		return Tokens{}, fmt.Errorf("find user for login: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return Tokens{}, ErrInvalidCredentials
	}

	return s.createSessionAndTokens(ctx, user)
}

// Refresh rotates a valid refresh-token session and returns a fresh token pair.
func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (Tokens, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return Tokens{}, ErrInvalidRefreshToken
	}

	session, err := s.refreshTokens.FindActiveSessionByHash(ctx, hashRefreshToken(rawRefreshToken))
	if err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return Tokens{}, ErrInvalidRefreshToken
		}

		return Tokens{}, fmt.Errorf("find refresh token session: %w", err)
	}

	accessToken, err := s.createAccessToken(&session.User)
	if err != nil {
		return Tokens{}, err
	}

	newRawRefreshToken, err := generateRefreshToken()
	if err != nil {
		return Tokens{}, err
	}
	nextSession := &model.RefreshToken{
		UserID:    session.UserID,
		TokenHash: hashRefreshToken(newRawRefreshToken),
		ExpiresAt: time.Now().UTC().Add(s.refreshTokenTTL),
	}
	if err := s.refreshTokens.RotateCurrentSession(ctx, session.ID, nextSession); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return Tokens{}, ErrInvalidRefreshToken
		}

		return Tokens{}, fmt.Errorf("rotate refresh token session: %w", err)
	}

	return Tokens{AccessToken: accessToken, RefreshToken: newRawRefreshToken}, nil
}

// Logout revokes a user's refresh-token session.
func (s *AuthService) Logout(ctx context.Context, userID uuid.UUID, rawRefreshToken string) error {
	if userID == uuid.Nil || strings.TrimSpace(rawRefreshToken) == "" {
		return ErrInvalidRefreshToken
	}

	session, err := s.refreshTokens.FindActiveSessionByHash(ctx, hashRefreshToken(rawRefreshToken))
	if err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return ErrInvalidRefreshToken
		}

		return fmt.Errorf("find refresh token session for logout: %w", err)
	}
	if session.UserID != userID {
		return ErrInvalidRefreshToken
	}

	if err := s.refreshTokens.RevokeSession(ctx, session.ID); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return ErrInvalidRefreshToken
		}

		return fmt.Errorf("revoke refresh token session: %w", err)
	}

	return nil
}

func (s *AuthService) createSessionAndTokens(ctx context.Context, user *model.User) (Tokens, error) {
	accessToken, err := s.createAccessToken(user)
	if err != nil {
		return Tokens{}, err
	}

	rawRefreshToken, err := generateRefreshToken()
	if err != nil {
		return Tokens{}, err
	}

	session := &model.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashRefreshToken(rawRefreshToken),
		ExpiresAt: time.Now().UTC().Add(s.refreshTokenTTL),
	}
	if err := s.refreshTokens.CreateSession(ctx, session); err != nil {
		return Tokens{}, fmt.Errorf("create refresh token session: %w", err)
	}

	return Tokens{AccessToken: accessToken, RefreshToken: rawRefreshToken}, nil
}

func (s *AuthService) createAccessToken(user *model.User) (string, error) {
	claims := accessTokenClaims{
		UserID: user.ID,
		Role:   string(user.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(s.accessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}

	return token, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func generateRefreshToken() (string, error) {
	value := make([]byte, refreshTokenSize)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}

func hashRefreshToken(rawToken string) string {
	hash := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(hash[:])
}

type accessTokenClaims struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
	jwt.RegisteredClaims
}
