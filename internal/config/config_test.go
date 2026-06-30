package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestLoadRequiresDatabaseURLAndJWTSecret(t *testing.T) {
	changeToEmptyDir(t)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")

	cfg, err := Load()
	if err == nil {
		t.Fatal("expected missing required variables error")
	}
	if cfg != nil {
		t.Fatalf("expected nil config, got %#v", cfg)
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected error to mention missing variables, got %q", err.Error())
	}
}

func TestLoadDefaults(t *testing.T) {
	changeToEmptyDir(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/movies?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("ACCESS_TOKEN_TTL", "")
	t.Setenv("REFRESH_TOKEN_TTL", "")
	t.Setenv("PORT", "")
	t.Setenv("SEED_ADMIN_EMAIL", "")
	t.Setenv("SEED_ADMIN_PASSWORD", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected config to load, got error: %v", err)
	}

	if cfg.AccessTokenTTL != 15*time.Minute {
		t.Fatalf("expected default access token TTL, got %s", cfg.AccessTokenTTL)
	}
	if cfg.RefreshTokenTTL != 168*time.Hour {
		t.Fatalf("expected default refresh token TTL, got %s", cfg.RefreshTokenTTL)
	}
	if cfg.Port != "8080" {
		t.Fatalf("expected default port, got %q", cfg.Port)
	}
	if cfg.SeedAdminEmail != "admin@example.com" {
		t.Fatalf("expected default seed admin email, got %q", cfg.SeedAdminEmail)
	}
}

func TestLoadRejectsInvalidDuration(t *testing.T) {
	changeToEmptyDir(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/movies?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("ACCESS_TOKEN_TTL", "not-a-duration")

	_, err := Load()
	if err == nil {
		t.Fatal("expected invalid duration error")
	}
	if !strings.Contains(err.Error(), "ACCESS_TOKEN_TTL") {
		t.Fatalf("expected error to mention ACCESS_TOKEN_TTL, got %q", err.Error())
	}
}

func TestValidateSeedConfigRequiresPassword(t *testing.T) {
	cfg := &Config{}

	err := cfg.ValidateSeedConfig()
	if err == nil {
		t.Fatal("expected seed password validation error")
	}
	if !strings.Contains(err.Error(), "SEED_ADMIN_PASSWORD") {
		t.Fatalf("expected error to mention SEED_ADMIN_PASSWORD, got %q", err.Error())
	}
}

func changeToEmptyDir(t *testing.T) {
	t.Helper()

	originalWorkingDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}

	emptyDir := t.TempDir()
	if err := os.Chdir(emptyDir); err != nil {
		t.Fatalf("change working directory: %v", err)
	}

	t.Cleanup(func() {
		if err := os.Chdir(originalWorkingDir); err != nil {
			t.Fatalf("restore working directory: %v", err)
		}
	})
}
