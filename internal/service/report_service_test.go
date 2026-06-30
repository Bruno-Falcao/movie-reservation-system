package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-reservation-system/internal/repository"
)

func TestReportServiceRejectsInvalidQueries(t *testing.T) {
	service := NewReportService(&reportStoreStub{})
	date := time.Date(2026, time.June, 20, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "invalid revenue group",
			call: func() error {
				_, err := service.Revenue(context.Background(), repository.RevenueGroup("invalid"), 1, 20)
				return err
			},
		},
		{
			name: "invalid top movie rank",
			call: func() error {
				_, err := service.TopMovies(context.Background(), repository.TopMoviesRank("invalid"), 1, 10)
				return err
			},
		},
		{
			name: "invalid date range",
			call: func() error {
				_, err := service.Reservations(context.Background(), repository.ReservationReportFilter{StartAt: &date, EndAt: &date}, 1, 20)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input error, got %v", err)
			}
		})
	}
}

func TestReportServiceOccupancyCalculatesRatio(t *testing.T) {
	store := &reportStoreStub{occupancyRecords: []repository.OccupancyReportRecord{
		{ShowtimeID: uuid.New(), BookedSeats: 3, TotalSeats: 4},
		{ShowtimeID: uuid.New(), BookedSeats: 0, TotalSeats: 0},
	}}
	service := NewReportService(store)

	page, err := service.Occupancy(context.Background(), nil, 1, 20)
	if err != nil {
		t.Fatalf("occupancy report: %v", err)
	}
	if len(page.Records) != 2 || page.Records[0].Ratio != 0.75 || page.Records[1].Ratio != 0 {
		t.Fatalf("unexpected occupancy ratios: %#v", page.Records)
	}
}

type reportStoreStub struct {
	occupancyRecords []repository.OccupancyReportRecord
}

func (s *reportStoreStub) ListReservations(_ context.Context, _ repository.ReservationReportFilter, _, _ int) ([]repository.ReservationReportRecord, int64, error) {
	return nil, 0, nil
}

func (s *reportStoreStub) Revenue(_ context.Context, _ repository.RevenueGroup, _, _ int) ([]repository.RevenueReportRecord, int64, error) {
	return nil, 0, nil
}

func (s *reportStoreStub) Occupancy(_ context.Context, _ *uuid.UUID, _, _ int) ([]repository.OccupancyReportRecord, int64, error) {
	return s.occupancyRecords, int64(len(s.occupancyRecords)), nil
}

func (s *reportStoreStub) TopMovies(_ context.Context, _ repository.TopMoviesRank, _, _ int) ([]repository.TopMovieReportRecord, int64, error) {
	return nil, 0, nil
}

var _ repository.ReportStore = (*reportStoreStub)(nil)
