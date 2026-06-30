package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
)

func TestAuthServiceSignup(t *testing.T) {
	tests := []struct {
		name      string
		email     string
		password  string
		existing  bool
		wantError error
	}{
		{
			name:     "creates a normalized user with a bcrypt hash",
			email:    "  ALICE@EXAMPLE.COM  ",
			password: "safe-password",
		},
		{
			name:      "rejects duplicate email",
			email:     "alice@example.com",
			password:  "safe-password",
			existing:  true,
			wantError: repository.ErrEmailAlreadyExists,
		},
		{
			name:      "rejects missing password",
			email:     "alice@example.com",
			wantError: ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := newMemoryUserStore()
			if tt.existing {
				addTestUser(t, users, tt.email, "existing-password")
			}
			sessions := newMemoryRefreshTokenStore(users)
			authService := NewAuthService(users, sessions, "test-secret", time.Minute, time.Hour)

			user, err := authService.Signup(context.Background(), tt.email, tt.password)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected error %v, got %v", tt.wantError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("signup: %v", err)
			}
			if user.Email != "alice@example.com" {
				t.Fatalf("expected normalized email, got %q", user.Email)
			}
			if user.Role != model.RoleUser {
				t.Fatalf("expected user role, got %q", user.Role)
			}
			if user.PasswordHash == tt.password {
				t.Fatal("password must not be stored as plaintext")
			}
			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(tt.password)); err != nil {
				t.Fatalf("expected bcrypt password hash: %v", err)
			}
		})
	}
}

func TestAuthServiceLoginRefreshAndLogout(t *testing.T) {
	users := newMemoryUserStore()
	user := addTestUser(t, users, "alice@example.com", "safe-password")
	sessions := newMemoryRefreshTokenStore(users)
	authService := NewAuthService(users, sessions, "test-secret", time.Minute, time.Hour)

	tokens, err := authService.Login(context.Background(), user.Email, "safe-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("expected access and refresh tokens")
	}
	assertAccessToken(t, tokens.AccessToken, "test-secret", user)

	firstSession, ok := sessions.findByHash(hashRefreshToken(tokens.RefreshToken))
	if !ok {
		t.Fatal("expected refresh token session to be stored")
	}
	if firstSession.TokenHash == tokens.RefreshToken {
		t.Fatal("raw refresh token must not be stored")
	}

	rotatedTokens, err := authService.Refresh(context.Background(), tokens.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotatedTokens.RefreshToken == tokens.RefreshToken {
		t.Fatal("expected refresh rotation to issue a new token")
	}
	if !sessions.sessions[firstSession.ID].Revoked {
		t.Fatal("expected previous refresh session to be revoked")
	}
	assertAccessToken(t, rotatedTokens.AccessToken, "test-secret", user)

	if _, err := authService.Refresh(context.Background(), tokens.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected rotated token to be invalid, got %v", err)
	}

	if err := authService.Logout(context.Background(), user.ID, rotatedTokens.RefreshToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := authService.Refresh(context.Background(), rotatedTokens.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected logged out token to be invalid, got %v", err)
	}
}

func TestAuthServiceLoginRejectsWrongPassword(t *testing.T) {
	users := newMemoryUserStore()
	user := addTestUser(t, users, "alice@example.com", "safe-password")
	sessions := newMemoryRefreshTokenStore(users)
	authService := NewAuthService(users, sessions, "test-secret", time.Minute, time.Hour)

	_, err := authService.Login(context.Background(), user.Email, "wrong-password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}

func TestAuthServiceLogoutRejectsAnotherUsersSession(t *testing.T) {
	users := newMemoryUserStore()
	user := addTestUser(t, users, "alice@example.com", "safe-password")
	otherUser := addTestUser(t, users, "bob@example.com", "other-password")
	sessions := newMemoryRefreshTokenStore(users)
	authService := NewAuthService(users, sessions, "test-secret", time.Minute, time.Hour)

	tokens, err := authService.Login(context.Background(), user.Email, "safe-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	err = authService.Logout(context.Background(), otherUser.ID, tokens.RefreshToken)
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected invalid refresh token, got %v", err)
	}
	if _, err := authService.Refresh(context.Background(), tokens.RefreshToken); err != nil {
		t.Fatalf("session should remain active after rejected logout: %v", err)
	}
}

func assertAccessToken(t *testing.T, tokenString, secret string, wantUser *model.User) {
	t.Helper()

	claims := &accessTokenClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		t.Fatalf("parse access token: %v", err)
	}
	if claims.UserID != wantUser.ID || claims.Role != string(wantUser.Role) {
		t.Fatalf("unexpected token claims: user_id=%s role=%q", claims.UserID, claims.Role)
	}
}

type memoryUserStore struct {
	byEmail map[string]*model.User
	byID    map[uuid.UUID]*model.User
}

func newMemoryUserStore() *memoryUserStore {
	return &memoryUserStore{
		byEmail: make(map[string]*model.User),
		byID:    make(map[uuid.UUID]*model.User),
	}
}

func (s *memoryUserStore) FindByEmail(_ context.Context, email string) (*model.User, error) {
	user, ok := s.byEmail[email]
	if !ok {
		return nil, repository.ErrUserNotFound
	}

	copy := *user
	return &copy, nil
}

func (s *memoryUserStore) Create(_ context.Context, user *model.User) error {
	if _, exists := s.byEmail[user.Email]; exists {
		return repository.ErrEmailAlreadyExists
	}
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now().UTC()
	}

	copy := *user
	s.byEmail[copy.Email] = &copy
	s.byID[copy.ID] = &copy
	return nil
}

func addTestUser(t *testing.T, store *memoryUserStore, email, password string) *model.User {
	t.Helper()

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	user := &model.User{
		BaseModel:    model.BaseModel{ID: uuid.New()},
		Email:        email,
		PasswordHash: string(passwordHash),
		Role:         model.RoleUser,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.Create(context.Background(), user); err != nil {
		t.Fatalf("store test user: %v", err)
	}

	return user
}

type memoryRefreshTokenStore struct {
	users    *memoryUserStore
	sessions map[uuid.UUID]*model.RefreshToken
	byHash   map[string]uuid.UUID
}

func newMemoryRefreshTokenStore(users *memoryUserStore) *memoryRefreshTokenStore {
	return &memoryRefreshTokenStore{
		users:    users,
		sessions: make(map[uuid.UUID]*model.RefreshToken),
		byHash:   make(map[string]uuid.UUID),
	}
}

func (s *memoryRefreshTokenStore) CreateSession(_ context.Context, session *model.RefreshToken) error {
	if session.ID == uuid.Nil {
		session.ID = uuid.New()
	}

	copy := *session
	s.sessions[copy.ID] = &copy
	s.byHash[copy.TokenHash] = copy.ID
	return nil
}

func (s *memoryRefreshTokenStore) FindActiveSessionByHash(_ context.Context, tokenHash string) (*model.RefreshToken, error) {
	id, ok := s.byHash[tokenHash]
	if !ok {
		return nil, repository.ErrSessionNotFound
	}

	session := s.sessions[id]
	if session.Revoked || !session.ExpiresAt.After(time.Now().UTC()) {
		return nil, repository.ErrSessionNotFound
	}

	user, ok := s.users.byID[session.UserID]
	if !ok {
		return nil, repository.ErrSessionNotFound
	}
	copy := *session
	copy.User = *user
	return &copy, nil
}

func (s *memoryRefreshTokenStore) RotateCurrentSession(_ context.Context, currentSessionID uuid.UUID, nextSession *model.RefreshToken) error {
	currentSession, ok := s.sessions[currentSessionID]
	if !ok || currentSession.Revoked || !currentSession.ExpiresAt.After(time.Now().UTC()) {
		return repository.ErrSessionNotFound
	}

	currentSession.Revoked = true
	return s.CreateSession(context.Background(), nextSession)
}

func (s *memoryRefreshTokenStore) RevokeSession(_ context.Context, sessionID uuid.UUID) error {
	session, ok := s.sessions[sessionID]
	if !ok || session.Revoked {
		return repository.ErrSessionNotFound
	}

	session.Revoked = true
	return nil
}

func (s *memoryRefreshTokenStore) findByHash(tokenHash string) (*model.RefreshToken, bool) {
	id, ok := s.byHash[tokenHash]
	if !ok {
		return nil, false
	}

	return s.sessions[id], true
}
