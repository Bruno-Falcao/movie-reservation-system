package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"movie-reservation-system/internal/model"
)

var (
	// ErrReservationNotFound indicates that no reservation matches the requested UUID.
	ErrReservationNotFound = errors.New("reservation not found")
	// ErrSeatsNotInShowtimeScreen indicates that one or more seats do not belong to the showtime screen.
	ErrSeatsNotInShowtimeScreen = errors.New("seats do not belong to the showtime screen")
	// ErrSeatsUnavailable indicates that one or more seats are already actively reserved.
	ErrSeatsUnavailable = errors.New("seats are unavailable")
	// ErrReservationNotActive indicates that the reservation was already cancelled.
	ErrReservationNotActive = errors.New("reservation is not active")
)

// ReservationStore defines persistence operations for booking and cancellation.
type ReservationStore interface {
	CreateReservation(ctx context.Context, userID, showtimeID uuid.UUID, seatIDs []uuid.UUID) (*model.Reservation, error)
	ListByUser(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.Reservation, int64, error)
	FindByID(ctx context.Context, id uuid.UUID) (*model.Reservation, error)
	Cancel(ctx context.Context, reservationID uuid.UUID, releasedAt time.Time) error
}

// GormReservationRepository persists reservations through GORM transactions.
type GormReservationRepository struct {
	db *gorm.DB
}

// NewGormReservationRepository creates a ReservationStore backed by the given GORM connection.
func NewGormReservationRepository(db *gorm.DB) *GormReservationRepository {
	return &GormReservationRepository{db: db}
}

// CreateReservation locks requested seats, verifies availability, and stores a confirmed reservation atomically.
func (r *GormReservationRepository) CreateReservation(
	ctx context.Context,
	userID, showtimeID uuid.UUID,
	seatIDs []uuid.UUID,
) (*model.Reservation, error) {
	var reservation model.Reservation
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var showtime model.Showtime
		if err := tx.First(&showtime, "id = ?", showtimeID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrShowtimeNotFound
			}

			return fmt.Errorf("find reservation showtime: %w", err)
		}

		lockedSeatIDs := append([]uuid.UUID(nil), seatIDs...)
		sort.Slice(lockedSeatIDs, func(i, j int) bool {
			return lockedSeatIDs[i].String() < lockedSeatIDs[j].String()
		})

		var seats []model.Seat
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("screen_id = ? AND id IN ?", showtime.ScreenID, lockedSeatIDs).
			Order("id ASC").Find(&seats).Error
		if err != nil {
			return fmt.Errorf("lock reservation seats: %w", err)
		}
		if len(seats) != len(lockedSeatIDs) {
			return ErrSeatsNotInShowtimeScreen
		}

		var activeReservationSeatCount int64
		err = tx.Model(&model.ReservationSeat{}).
			Where("showtime_id = ? AND seat_id IN ? AND released_at IS NULL", showtimeID, lockedSeatIDs).
			Count(&activeReservationSeatCount).Error
		if err != nil {
			return fmt.Errorf("check active seat reservations: %w", err)
		}
		if activeReservationSeatCount > 0 {
			return ErrSeatsUnavailable
		}

		reservation = model.Reservation{
			BaseModel:  model.BaseModel{ID: uuid.New()},
			UserID:     userID,
			ShowtimeID: showtimeID,
			TotalPrice: showtime.TicketPrice.Mul(decimal.NewFromInt(int64(len(lockedSeatIDs)))),
			Status:     model.ReservationStatusConfirmed,
		}
		if err := tx.Create(&reservation).Error; err != nil {
			return fmt.Errorf("create reservation: %w", err)
		}

		reservationSeats := make([]model.ReservationSeat, 0, len(lockedSeatIDs))
		seatsByID := make(map[uuid.UUID]model.Seat, len(seats))
		for _, seat := range seats {
			seatsByID[seat.ID] = seat
		}
		for _, seatID := range lockedSeatIDs {
			reservationSeats = append(reservationSeats, model.ReservationSeat{
				BaseModel:      model.BaseModel{ID: uuid.New()},
				ReservationID:  reservation.ID,
				ShowtimeID:     showtimeID,
				SeatID:         seatID,
				PriceAtBooking: showtime.TicketPrice,
				Seat:           seatsByID[seatID],
			})
		}
		if err := tx.CreateInBatches(&reservationSeats, 500).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrSeatsUnavailable
			}

			return fmt.Errorf("create reservation seats: %w", err)
		}

		reservation.Showtime = showtime
		reservation.ReservationSeats = reservationSeats
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &reservation, nil
}

// ListByUser returns one user's reservations and their total count.
func (r *GormReservationRepository) ListByUser(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.Reservation, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Reservation{}).Where("user_id = ?", userID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count user reservations: %w", err)
	}

	var reservations []model.Reservation
	err := query.Preload("Showtime").Preload("ReservationSeats.Seat").
		Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&reservations).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list user reservations: %w", err)
	}

	return reservations, total, nil
}

// FindByID returns a reservation with the showtime and booked seats required for cancellation checks.
func (r *GormReservationRepository) FindByID(ctx context.Context, id uuid.UUID) (*model.Reservation, error) {
	var reservation model.Reservation
	err := r.db.WithContext(ctx).Preload("Showtime").Preload("ReservationSeats.Seat").First(&reservation, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReservationNotFound
		}

		return nil, fmt.Errorf("find reservation by ID: %w", err)
	}

	return &reservation, nil
}

// Cancel marks a confirmed reservation cancelled and releases all its seats atomically.
func (r *GormReservationRepository) Cancel(ctx context.Context, reservationID uuid.UUID, releasedAt time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Reservation{}).
			Where("id = ? AND status = ?", reservationID, model.ReservationStatusConfirmed).
			Update("status", model.ReservationStatusCancelled)
		if result.Error != nil {
			return fmt.Errorf("cancel reservation: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return ErrReservationNotActive
		}

		if err := tx.Model(&model.ReservationSeat{}).
			Where("reservation_id = ? AND released_at IS NULL", reservationID).
			Update("released_at", releasedAt.UTC()).Error; err != nil {
			return fmt.Errorf("release reservation seats: %w", err)
		}

		return nil
	})
}
