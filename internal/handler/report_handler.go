package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"movie-reservation-system/internal/dto"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

const reportDateFormat = "2006-01-02"

// ReportingService defines the reporting operations exposed to administrators.
type ReportingService interface {
	Reservations(ctx context.Context, filter repository.ReservationReportFilter, page, limit int) (service.ReservationReportPage, error)
	Revenue(ctx context.Context, group repository.RevenueGroup, page, limit int) (service.RevenueReportPage, error)
	Occupancy(ctx context.Context, showtimeID *uuid.UUID, page, limit int) (service.OccupancyReportPage, error)
	TopMovies(ctx context.Context, rank repository.TopMoviesRank, page, limit int) (service.TopMoviesReportPage, error)
}

// ReportHandler handles administrator-only reporting endpoints.
type ReportHandler struct {
	reports ReportingService
}

// NewReportHandler creates a ReportHandler with its service dependency.
func NewReportHandler(reports ReportingService) *ReportHandler {
	return &ReportHandler{reports: reports}
}

// RegisterRoutes mounts report routes on an admin-protected router.
func (h *ReportHandler) RegisterRoutes(router chi.Router) {
	router.Get("/reports/reservations", h.reservations)
	router.Get("/reports/revenue", h.revenue)
	router.Get("/reports/occupancy", h.occupancy)
	router.Get("/reports/top-movies", h.topMovies)
}

func (h *ReportHandler) reservations(w http.ResponseWriter, r *http.Request) {
	filter, err := reservationReportFilterFromQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	pagination := dto.ParsePagination(r)

	page, err := h.reports.Reservations(r.Context(), filter, pagination.Page, pagination.Limit)
	if err != nil {
		writeReportError(w, err)
		return
	}

	records := make([]reservationReportResponse, 0, len(page.Records))
	for _, record := range page.Records {
		records = append(records, reservationReportResponse{
			ReservationID: record.ReservationID.String(),
			UserID:        record.UserID.String(),
			UserEmail:     record.UserEmail,
			ShowtimeID:    record.ShowtimeID.String(),
			MovieID:       record.MovieID.String(),
			MovieTitle:    record.MovieTitle,
			ShowtimeStart: record.ShowtimeStart,
			TotalPrice:    record.TotalPrice,
			Status:        record.Status,
			CreatedAt:     record.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, reservationReportListResponse{Data: records, Page: page.Page, Limit: page.Limit, Total: page.Total})
}

func (h *ReportHandler) revenue(w http.ResponseWriter, r *http.Request) {
	group := repository.RevenueGroup(r.URL.Query().Get("group_by"))
	if group == "" {
		group = repository.RevenueGroupMovie
	}
	pagination := dto.ParsePagination(r)

	page, err := h.reports.Revenue(r.Context(), group, pagination.Page, pagination.Limit)
	if err != nil {
		writeReportError(w, err)
		return
	}

	records := make([]revenueReportResponse, 0, len(page.Records))
	for _, record := range page.Records {
		response := revenueReportResponse{
			MovieID:          record.MovieID.String(),
			MovieTitle:       record.MovieTitle,
			ConfirmedRevenue: record.ConfirmedRevenue,
			CancelledRevenue: record.CancelledRevenue,
		}
		if record.ShowtimeID != nil {
			response.ShowtimeID = record.ShowtimeID.String()
		}
		response.ShowtimeStart = record.ShowtimeStart
		records = append(records, response)
	}
	writeJSON(w, http.StatusOK, revenueReportListResponse{Data: records, Page: page.Page, Limit: page.Limit, Total: page.Total})
}

func (h *ReportHandler) occupancy(w http.ResponseWriter, r *http.Request) {
	showtimeID, err := optionalUUIDQuery(r, "showtime_id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid showtime ID"})
		return
	}
	pagination := dto.ParsePagination(r)

	page, err := h.reports.Occupancy(r.Context(), showtimeID, pagination.Page, pagination.Limit)
	if err != nil {
		writeReportError(w, err)
		return
	}

	records := make([]occupancyReportResponse, 0, len(page.Records))
	for _, record := range page.Records {
		records = append(records, occupancyReportResponse{
			ShowtimeID:  record.ShowtimeID.String(),
			MovieID:     record.MovieID.String(),
			MovieTitle:  record.MovieTitle,
			ScreenID:    record.ScreenID.String(),
			ScreenName:  record.ScreenName,
			StartTime:   record.StartTime,
			BookedSeats: record.BookedSeats,
			TotalSeats:  record.TotalSeats,
			Ratio:       record.Ratio,
		})
	}
	writeJSON(w, http.StatusOK, occupancyReportListResponse{Data: records, Page: page.Page, Limit: page.Limit, Total: page.Total})
}

func (h *ReportHandler) topMovies(w http.ResponseWriter, r *http.Request) {
	rank := repository.TopMoviesRank(r.URL.Query().Get("rank_by"))
	if rank == "" {
		rank = repository.TopMoviesRankReservations
	}
	pagination := reportPagination(r, 10)

	page, err := h.reports.TopMovies(r.Context(), rank, pagination.Page, pagination.Limit)
	if err != nil {
		writeReportError(w, err)
		return
	}

	records := make([]topMovieReportResponse, 0, len(page.Records))
	for _, record := range page.Records {
		records = append(records, topMovieReportResponse{
			MovieID:               record.MovieID.String(),
			MovieTitle:            record.MovieTitle,
			ConfirmedReservations: record.ConfirmedReservations,
			ConfirmedRevenue:      record.ConfirmedRevenue,
		})
	}
	writeJSON(w, http.StatusOK, topMovieReportListResponse{Data: records, Page: page.Page, Limit: page.Limit, Total: page.Total})
}

type reservationReportResponse struct {
	ReservationID string                  `json:"reservation_id"`
	UserID        string                  `json:"user_id"`
	UserEmail     string                  `json:"user_email"`
	ShowtimeID    string                  `json:"showtime_id"`
	MovieID       string                  `json:"movie_id"`
	MovieTitle    string                  `json:"movie_title"`
	ShowtimeStart time.Time               `json:"showtime_start"`
	TotalPrice    decimal.Decimal         `json:"total_price"`
	Status        model.ReservationStatus `json:"status"`
	CreatedAt     time.Time               `json:"created_at"`
}

type reservationReportListResponse struct {
	Data  []reservationReportResponse `json:"data"`
	Page  int                         `json:"page"`
	Limit int                         `json:"limit"`
	Total int64                       `json:"total"`
}

type revenueReportResponse struct {
	MovieID          string          `json:"movie_id"`
	MovieTitle       string          `json:"movie_title"`
	ShowtimeID       string          `json:"showtime_id,omitempty"`
	ShowtimeStart    *time.Time      `json:"showtime_start,omitempty"`
	ConfirmedRevenue decimal.Decimal `json:"confirmed_revenue"`
	CancelledRevenue decimal.Decimal `json:"cancelled_revenue"`
}

type revenueReportListResponse struct {
	Data  []revenueReportResponse `json:"data"`
	Page  int                     `json:"page"`
	Limit int                     `json:"limit"`
	Total int64                   `json:"total"`
}

type occupancyReportResponse struct {
	ShowtimeID  string    `json:"showtime_id"`
	MovieID     string    `json:"movie_id"`
	MovieTitle  string    `json:"movie_title"`
	ScreenID    string    `json:"screen_id"`
	ScreenName  string    `json:"screen_name"`
	StartTime   time.Time `json:"start_time"`
	BookedSeats int64     `json:"booked_seats"`
	TotalSeats  int64     `json:"total_seats"`
	Ratio       float64   `json:"ratio"`
}

type occupancyReportListResponse struct {
	Data  []occupancyReportResponse `json:"data"`
	Page  int                       `json:"page"`
	Limit int                       `json:"limit"`
	Total int64                     `json:"total"`
}

type topMovieReportResponse struct {
	MovieID               string          `json:"movie_id"`
	MovieTitle            string          `json:"movie_title"`
	ConfirmedReservations int64           `json:"confirmed_reservations"`
	ConfirmedRevenue      decimal.Decimal `json:"confirmed_revenue"`
}

type topMovieReportListResponse struct {
	Data  []topMovieReportResponse `json:"data"`
	Page  int                      `json:"page"`
	Limit int                      `json:"limit"`
	Total int64                    `json:"total"`
}

func reservationReportFilterFromQuery(r *http.Request) (repository.ReservationReportFilter, error) {
	startDate, err := optionalReportDate(r, "start_date")
	if err != nil {
		return repository.ReservationReportFilter{}, errors.New("start_date must use YYYY-MM-DD")
	}
	endDate, err := optionalReportDate(r, "end_date")
	if err != nil {
		return repository.ReservationReportFilter{}, errors.New("end_date must use YYYY-MM-DD")
	}
	if startDate != nil && endDate != nil && startDate.After(*endDate) {
		return repository.ReservationReportFilter{}, errors.New("start_date must not be after end_date")
	}

	movieID, err := optionalUUIDQuery(r, "movie_id")
	if err != nil {
		return repository.ReservationReportFilter{}, errors.New("invalid movie ID")
	}
	showtimeID, err := optionalUUIDQuery(r, "showtime_id")
	if err != nil {
		return repository.ReservationReportFilter{}, errors.New("invalid showtime ID")
	}

	filter := repository.ReservationReportFilter{StartAt: startDate, MovieID: movieID, ShowtimeID: showtimeID}
	if endDate != nil {
		endAt := endDate.AddDate(0, 0, 1)
		filter.EndAt = &endAt
	}

	return filter, nil
}

func optionalReportDate(r *http.Request, key string) (*time.Time, error) {
	rawDate := r.URL.Query().Get(key)
	if rawDate == "" {
		return nil, nil
	}

	date, err := time.Parse(reportDateFormat, rawDate)
	if err != nil {
		return nil, err
	}

	return &date, nil
}

func optionalUUIDQuery(r *http.Request, key string) (*uuid.UUID, error) {
	rawID := r.URL.Query().Get(key)
	if rawID == "" {
		return nil, nil
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, err
	}

	return &id, nil
}

func reportPagination(r *http.Request, defaultLimit int) dto.PaginationParams {
	pagination := dto.ParsePagination(r)
	if r.URL.Query().Get("limit") == "" {
		pagination.Limit = defaultLimit
	}

	return pagination
}

func writeReportError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrInvalidInput) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid report query"})
		return
	}

	writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
}
