// Package dto contains request and response data transfer objects.
package dto

import (
	"net/http"
	"strconv"
)

const (
	defaultPage  = 1
	defaultLimit = 20
	maxLimit     = 100
)

// PaginationParams contains normalized pagination query parameters.
type PaginationParams struct {
	Page  int
	Limit int
}

// ParsePagination reads page and limit query parameters with safe defaults.
func ParsePagination(r *http.Request) PaginationParams {
	return PaginationParams{
		Page:  positiveIntQuery(r, "page", defaultPage),
		Limit: cappedPositiveIntQuery(r, "limit", defaultLimit, maxLimit),
	}
}

func positiveIntQuery(r *http.Request, key string, fallback int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || value < 1 {
		return fallback
	}

	return value
}

func cappedPositiveIntQuery(r *http.Request, key string, fallback int, maxValue int) int {
	value := positiveIntQuery(r, key, fallback)
	if value > maxValue {
		return maxValue
	}

	return value
}
