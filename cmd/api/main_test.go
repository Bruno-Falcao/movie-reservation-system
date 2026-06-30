package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"movie-reservation-system/internal/config"
)

func TestHealth(t *testing.T) {
	router := buildRouter(&config.Config{JWTSecret: "secret"}, nil)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}

	if body["status"] != "ok" {
		t.Fatalf("expected ok status, got %q", body["status"])
	}
}
