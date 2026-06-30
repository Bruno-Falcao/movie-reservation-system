package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"movie-reservation-system/internal/repository"
)

// ReservationReportPage is a paginated reservation-report result.
type ReservationReportPage struct {
	Records []repository.ReservationReportRecord
	Total   int64
	Page    int
	Limit   int
}

// RevenueReportPage is a paginated revenue-report result.
type RevenueReportPage struct {
	Records []repository.RevenueReportRecord
	Total   int64
	Page    int
	Limit   int
}

// OccupancyReportPage is a paginated occupancy-report result.
type OccupancyReportPage struct {
	Records []OccupancyRecord
	Total   int64
	Page    int
	Limit   int
}

// OccupancyRecord augments repository counts with a computed ratio.
type OccupancyRecord struct {
	repository.OccupancyReportRecord
	Ratio float64
}

// TopMoviesReportPage is a paginated top-movie report result.
type TopMoviesReportPage struct {
	Records []repository.TopMovieReportRecord
	Total   int64
	Page    int
	Limit   int
}

// ReportService coordinates administrative reporting queries.
type ReportService struct {
	reports repository.ReportStore
}

// NewReportService creates a ReportService with its persistence dependency.
func NewReportService(reports repository.ReportStore) *ReportService {
	return &ReportService{reports: reports}
}

// Reservations lists reservations filtered by creation date, movie, or showtime.
func (s *ReportService) Reservations(
	ctx context.Context,
	filter repository.ReservationReportFilter,
	page, limit int,
) (ReservationReportPage, error) {
	if !isValidPage(page, limit) || invalidDateRange(filter.StartAt, filter.EndAt) {
		return ReservationReportPage{}, ErrInvalidInput
	}

	records, total, err := s.reports.ListReservations(ctx, filter, pageOffset(page, limit), limit)
	if err != nil {
		return ReservationReportPage{}, fmt.Errorf("list reservation report: %w", err)
	}

	return ReservationReportPage{Records: records, Total: total, Page: page, Limit: limit}, nil
}

// Revenue reports confirmed and cancelled revenue by movie or showtime.
func (s *ReportService) Revenue(ctx context.Context, group repository.RevenueGroup, page, limit int) (RevenueReportPage, error) {
	if !isValidPage(page, limit) || (group != repository.RevenueGroupMovie && group != repository.RevenueGroupShowtime) {
		return RevenueReportPage{}, ErrInvalidInput
	}

	records, total, err := s.reports.Revenue(ctx, group, pageOffset(page, limit), limit)
	if err != nil {
		return RevenueReportPage{}, fmt.Errorf("get revenue report: %w", err)
	}

	return RevenueReportPage{Records: records, Total: total, Page: page, Limit: limit}, nil
}

// Occupancy reports real-time booked-seat ratios by showtime.
func (s *ReportService) Occupancy(ctx context.Context, showtimeID *uuid.UUID, page, limit int) (OccupancyReportPage, error) {
	if !isValidPage(page, limit) {
		return OccupancyReportPage{}, ErrInvalidInput
	}

	records, total, err := s.reports.Occupancy(ctx, showtimeID, pageOffset(page, limit), limit)
	if err != nil {
		return OccupancyReportPage{}, fmt.Errorf("get occupancy report: %w", err)
	}

	result := make([]OccupancyRecord, 0, len(records))
	for _, record := range records {
		ratio := 0.0
		if record.TotalSeats > 0 {
			ratio = float64(record.BookedSeats) / float64(record.TotalSeats)
		}
		result = append(result, OccupancyRecord{OccupancyReportRecord: record, Ratio: ratio})
	}

	return OccupancyReportPage{Records: result, Total: total, Page: page, Limit: limit}, nil
}

// TopMovies ranks movies using confirmed reservations or confirmed revenue.
func (s *ReportService) TopMovies(ctx context.Context, rank repository.TopMoviesRank, page, limit int) (TopMoviesReportPage, error) {
	if !isValidPage(page, limit) || (rank != repository.TopMoviesRankReservations && rank != repository.TopMoviesRankRevenue) {
		return TopMoviesReportPage{}, ErrInvalidInput
	}

	records, total, err := s.reports.TopMovies(ctx, rank, pageOffset(page, limit), limit)
	if err != nil {
		return TopMoviesReportPage{}, fmt.Errorf("get top movies report: %w", err)
	}

	return TopMoviesReportPage{Records: records, Total: total, Page: page, Limit: limit}, nil
}

func isValidPage(page, limit int) bool {
	return page > 0 && limit > 0 && limit <= 100
}

func pageOffset(page, limit int) int {
	return (page - 1) * limit
}

func invalidDateRange(startAt, endAt *time.Time) bool {
	return startAt != nil && endAt != nil && !startAt.Before(*endAt)
}
