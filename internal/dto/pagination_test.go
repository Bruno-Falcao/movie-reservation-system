package dto

import (
	"net/http"
	"testing"
)

func TestParsePagination(t *testing.T) {
	tests := []struct {
		name      string
		rawURL    string
		wantPage  int
		wantLimit int
	}{
		{
			name:      "defaults",
			rawURL:    "/movies",
			wantPage:  1,
			wantLimit: 20,
		},
		{
			name:      "valid values",
			rawURL:    "/movies?page=3&limit=50",
			wantPage:  3,
			wantLimit: 50,
		},
		{
			name:      "invalid values use defaults",
			rawURL:    "/movies?page=0&limit=abc",
			wantPage:  1,
			wantLimit: 20,
		},
		{
			name:      "limit is capped",
			rawURL:    "/movies?page=2&limit=500",
			wantPage:  2,
			wantLimit: 100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, tt.rawURL, nil)
			if err != nil {
				t.Fatalf("build request: %v", err)
			}

			got := ParsePagination(request)
			if got.Page != tt.wantPage || got.Limit != tt.wantLimit {
				t.Fatalf("expected page=%d limit=%d, got page=%d limit=%d", tt.wantPage, tt.wantLimit, got.Page, got.Limit)
			}
		})
	}
}
