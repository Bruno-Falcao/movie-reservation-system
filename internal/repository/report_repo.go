package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"movie-reservation-system/internal/model"
)

// ReservationReportFilter limits reservation-report results.
type ReservationReportFilter struct {
	StartAt    *time.Time
	EndAt      *time.Time
	MovieID    *uuid.UUID
	ShowtimeID *uuid.UUID
}

// ReservationReportRecord is a reservation enriched with reporting context.
type ReservationReportRecord struct {
	ReservationID uuid.UUID
	UserID        uuid.UUID
	UserEmail     string
	ShowtimeID    uuid.UUID
	MovieID       uuid.UUID
	MovieTitle    string
	ShowtimeStart time.Time
	TotalPrice    decimal.Decimal
	Status        model.ReservationStatus
	CreatedAt     time.Time
}

// RevenueGroup identifies the aggregation dimension for revenue reporting.
type RevenueGroup string

const (
	// RevenueGroupMovie aggregates revenue by movie.
	RevenueGroupMovie RevenueGroup = "movie"
	// RevenueGroupShowtime aggregates revenue by showtime.
	RevenueGroupShowtime RevenueGroup = "showtime"
)

// RevenueReportRecord contains confirmed and cancelled value totals for one aggregation group.
type RevenueReportRecord struct {
	MovieID          uuid.UUID
	MovieTitle       string
	ShowtimeID       *uuid.UUID
	ShowtimeStart    *time.Time
	ConfirmedRevenue decimal.Decimal
	CancelledRevenue decimal.Decimal
}

// OccupancyReportRecord contains live booked and total seat counts for a showtime.
type OccupancyReportRecord struct {
	ShowtimeID  uuid.UUID
	MovieID     uuid.UUID
	MovieTitle  string
	ScreenID    uuid.UUID
	ScreenName  string
	StartTime   time.Time
	BookedSeats int64
	TotalSeats  int64
}

// TopMoviesRank identifies the aggregation used to rank movies.
type TopMoviesRank string

const (
	// TopMoviesRankReservations orders movies by confirmed reservation count.
	TopMoviesRankReservations TopMoviesRank = "reservations"
	// TopMoviesRankRevenue orders movies by confirmed revenue.
	TopMoviesRankRevenue TopMoviesRank = "revenue"
)

// TopMovieReportRecord contains confirmed reservation and revenue totals for one movie.
type TopMovieReportRecord struct {
	MovieID               uuid.UUID
	MovieTitle            string
	ConfirmedReservations int64
	ConfirmedRevenue      decimal.Decimal
}

// ReportStore defines reporting-query persistence operations.
type ReportStore interface {
	ListReservations(ctx context.Context, filter ReservationReportFilter, offset, limit int) ([]ReservationReportRecord, int64, error)
	Revenue(ctx context.Context, group RevenueGroup, offset, limit int) ([]RevenueReportRecord, int64, error)
	Occupancy(ctx context.Context, showtimeID *uuid.UUID, offset, limit int) ([]OccupancyReportRecord, int64, error)
	TopMovies(ctx context.Context, rank TopMoviesRank, offset, limit int) ([]TopMovieReportRecord, int64, error)
}

// GormReportRepository executes reporting aggregations against PostgreSQL.
type GormReportRepository struct {
	db *gorm.DB
}

// NewGormReportRepository creates a ReportStore backed by the given GORM connection.
func NewGormReportRepository(db *gorm.DB) *GormReportRepository {
	return &GormReportRepository{db: db}
}

// ListReservations returns enriched reservations subject to optional reporting filters.
func (r *GormReportRepository) ListReservations(
	ctx context.Context,
	filter ReservationReportFilter,
	offset, limit int,
) ([]ReservationReportRecord, int64, error) {
	query := r.db.WithContext(ctx).Table("reservations AS r").
		Joins("JOIN users AS u ON u.id = r.user_id").
		Joins("JOIN showtimes AS st ON st.id = r.showtime_id").
		Joins("JOIN movies AS m ON m.id = st.movie_id")
	query = applyReservationReportFilter(query, filter)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count report reservations: %w", err)
	}

	var records []ReservationReportRecord
	err := query.Select(`
r.id AS reservation_id, r.user_id, u.email AS user_email, r.showtime_id,
st.movie_id, m.title AS movie_title, st.start_time AS showtime_start,
r.total_price, r.status, r.created_at`).
		Order("r.created_at DESC, r.id DESC").Offset(offset).Limit(limit).Scan(&records).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list report reservations: %w", err)
	}

	return records, total, nil
}

// Revenue returns net confirmed revenue and separate cancelled amounts by movie or showtime.
func (r *GormReportRepository) Revenue(
	ctx context.Context,
	group RevenueGroup,
	offset, limit int,
) ([]RevenueReportRecord, int64, error) {
	query := r.db.WithContext(ctx).Table("movies AS m").
		Joins("LEFT JOIN showtimes AS st ON st.movie_id = m.id").
		Joins("LEFT JOIN reservation_seats AS rs ON rs.showtime_id = st.id").
		Joins("LEFT JOIN reservations AS r ON r.id = rs.reservation_id")

	var total int64
	var records []RevenueReportRecord
	switch group {
	case RevenueGroupMovie:
		if err := query.Distinct("m.id").Count(&total).Error; err != nil {
			return nil, 0, fmt.Errorf("count movie revenue groups: %w", err)
		}
		err := query.Select(`
m.id AS movie_id, m.title AS movie_title, NULL::uuid AS showtime_id, NULL::timestamptz AS showtime_start,
COALESCE(SUM(CASE WHEN r.status = 'confirmed' THEN rs.price_at_booking ELSE 0 END), 0) AS confirmed_revenue,
COALESCE(SUM(CASE WHEN r.status = 'cancelled' THEN rs.price_at_booking ELSE 0 END), 0) AS cancelled_revenue`).
			Group("m.id, m.title").Order("confirmed_revenue DESC, m.title ASC").Offset(offset).Limit(limit).Scan(&records).Error
		if err != nil {
			return nil, 0, fmt.Errorf("report revenue by movie: %w", err)
		}
	case RevenueGroupShowtime:
		query = query.Where("st.id IS NOT NULL")
		if err := query.Distinct("st.id").Count(&total).Error; err != nil {
			return nil, 0, fmt.Errorf("count showtime revenue groups: %w", err)
		}
		err := query.Select(`
m.id AS movie_id, m.title AS movie_title, st.id AS showtime_id, st.start_time AS showtime_start,
COALESCE(SUM(CASE WHEN r.status = 'confirmed' THEN rs.price_at_booking ELSE 0 END), 0) AS confirmed_revenue,
COALESCE(SUM(CASE WHEN r.status = 'cancelled' THEN rs.price_at_booking ELSE 0 END), 0) AS cancelled_revenue`).
			Group("m.id, m.title, st.id, st.start_time").Order("confirmed_revenue DESC, st.start_time ASC").Offset(offset).Limit(limit).Scan(&records).Error
		if err != nil {
			return nil, 0, fmt.Errorf("report revenue by showtime: %w", err)
		}
	default:
		return nil, 0, fmt.Errorf("unsupported revenue group %q", group)
	}

	return records, total, nil
}

// Occupancy returns real-time occupancy totals for one or more showtimes.
func (r *GormReportRepository) Occupancy(
	ctx context.Context,
	showtimeID *uuid.UUID,
	offset, limit int,
) ([]OccupancyReportRecord, int64, error) {
	query := r.db.WithContext(ctx).Table("showtimes AS st").
		Joins("JOIN movies AS m ON m.id = st.movie_id").
		Joins("JOIN screens AS sc ON sc.id = st.screen_id").
		Joins("LEFT JOIN seats AS s ON s.screen_id = st.screen_id").
		Joins("LEFT JOIN reservation_seats AS rs ON rs.showtime_id = st.id AND rs.seat_id = s.id AND rs.released_at IS NULL").
		Joins("LEFT JOIN reservations AS r ON r.id = rs.reservation_id AND r.status = 'confirmed'")
	if showtimeID != nil {
		query = query.Where("st.id = ?", *showtimeID)
	}

	groupBy := "st.id, st.movie_id, m.title, st.screen_id, sc.name, st.start_time"
	var total int64
	if err := query.Distinct("st.id").Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count occupancy groups: %w", err)
	}

	var records []OccupancyReportRecord
	err := query.Select(`
st.id AS showtime_id, st.movie_id, m.title AS movie_title, st.screen_id, sc.name AS screen_name, st.start_time,
COUNT(DISTINCT s.id) AS total_seats,
COUNT(DISTINCT CASE WHEN r.id IS NOT NULL THEN rs.seat_id END) AS booked_seats`).
		Group(groupBy).Order("st.start_time ASC, st.id ASC").Offset(offset).Limit(limit).Scan(&records).Error
	if err != nil {
		return nil, 0, fmt.Errorf("report occupancy: %w", err)
	}

	return records, total, nil
}

// TopMovies returns movies ranked by confirmed reservations or confirmed revenue.
func (r *GormReportRepository) TopMovies(
	ctx context.Context,
	rank TopMoviesRank,
	offset, limit int,
) ([]TopMovieReportRecord, int64, error) {
	query := r.db.WithContext(ctx).Table("movies AS m").
		Joins("JOIN showtimes AS st ON st.movie_id = m.id").
		Joins("JOIN reservations AS r ON r.showtime_id = st.id AND r.status = 'confirmed'").
		Joins("LEFT JOIN reservation_seats AS rs ON rs.reservation_id = r.id")

	var total int64
	if err := query.Distinct("m.id").Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count top movie groups: %w", err)
	}

	orderBy := "confirmed_reservations DESC, m.title ASC"
	if rank == TopMoviesRankRevenue {
		orderBy = "confirmed_revenue DESC, m.title ASC"
	}

	var records []TopMovieReportRecord
	err := query.Select(`
m.id AS movie_id, m.title AS movie_title,
COUNT(DISTINCT r.id) AS confirmed_reservations,
COALESCE(SUM(rs.price_at_booking), 0) AS confirmed_revenue`).
		Group("m.id, m.title").Order(orderBy).Offset(offset).Limit(limit).Scan(&records).Error
	if err != nil {
		return nil, 0, fmt.Errorf("report top movies: %w", err)
	}

	return records, total, nil
}

func applyReservationReportFilter(query *gorm.DB, filter ReservationReportFilter) *gorm.DB {
	if filter.StartAt != nil {
		query = query.Where("r.created_at >= ?", *filter.StartAt)
	}
	if filter.EndAt != nil {
		query = query.Where("r.created_at < ?", *filter.EndAt)
	}
	if filter.MovieID != nil {
		query = query.Where("st.movie_id = ?", *filter.MovieID)
	}
	if filter.ShowtimeID != nil {
		query = query.Where("r.showtime_id = ?", *filter.ShowtimeID)
	}

	return query
}
