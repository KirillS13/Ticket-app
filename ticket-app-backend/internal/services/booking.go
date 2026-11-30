package services

import (
	"Ticket-app/internal/domain"
	"Ticket-app/internal/metrics"
	"Ticket-app/internal/queue"
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
)

func (service *Service) BookTicket(ctx context.Context, userId int64, eventId int64, seats []domain.ReleaseSeat, publisher *queue.Publisher) (err error) {
	defer func() {
		if errors.Is(err, domain.ErrTicketBooked) {
			metrics.BookingTotal.WithLabelValues("booked").Inc()
			return
		}
		if errors.Is(err, domain.ErrWrongUser) || errors.Is(err, domain.NotFound) {
			metrics.BookingTotal.WithLabelValues("wrong").Inc()
			return
		}
		if err == nil {
			metrics.BookingTotal.WithLabelValues("success").Inc()
			return
		}
		metrics.BookingTotal.WithLabelValues("failed").Inc()
	}()

	keys := make([]string, 0, len(seats))
	for _, seat := range seats {
		key := fmt.Sprintf("hold:event:%d:seat:%d-%d", eventId, seat.Row, seat.Column)
		allKeys, _ := service.redisClient.Keys(ctx, "hold:*").Result()
		log.Printf("BOOKING DEBUG: looking for key=%q, userId=%d, existing hold keys in redis=%v", key, userId, allKeys)
		id, err := service.redisClient.Get(ctx, key).Int64()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				return domain.NotFound
			}
			return fmt.Errorf("get id: %w", err)
		}
		if id != userId {
			return domain.ErrWrongUser
		}

		keys = append(keys, key)
	}
	events := make([]domain.TicketBookedEvent, 0, len(seats))
	tx, err := service.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, seat := range seats {
		var seatId int64
		var seatStatus string

		req := `SELECT id, status FROM seats WHERE event_id = $1 AND row_number = $2 AND line_number = $3 FOR UPDATE`
		err = tx.QueryRow(ctx, req, eventId, seat.Row, seat.Column).Scan(&seatId, &seatStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			insertSeatReq := `INSERT INTO seats (event_id, row_number, line_number, status) VALUES ($1, $2, $3, 'booked') RETURNING id`
			err = tx.QueryRow(ctx, insertSeatReq, eventId, seat.Row, seat.Column).Scan(&seatId)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return domain.ErrTicketBooked
				}
				return fmt.Errorf("failed to create seat: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("get seat: %w", err)
		} else {
			if seatStatus == "booked" || seatStatus == "occupied" {
				return domain.ErrTicketBooked
			}
			_, err = tx.Exec(ctx, `UPDATE seats SET status = 'booked' WHERE id = $1`, seatId)
			if err != nil {
				return fmt.Errorf("failed to update seat status: %w", err)
			}
		}

		expiresAt := time.Now().Add(7 * 24 * time.Hour)
		insertBookingReq := `
			INSERT INTO bookings (user_id, event_id, seat_id, created_at, expires_at, status)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`
		var bookingId int64
		err = tx.QueryRow(ctx, insertBookingReq, userId, eventId, seatId, time.Now(), expiresAt, "CONFIRMED").Scan(&bookingId)
		if err != nil {
			return fmt.Errorf("failed to insert booking: %w", err)
		}
		events = append(events, domain.TicketBookedEvent{
			BookingId: bookingId,
			UserId:    userId,
			SeatInfo:  fmt.Sprintf("Row %d Seat %d", seat.Row, seat.Column),
		})
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	err = service.redisClient.Del(ctx, keys...).Err()
	if err != nil {
		log.Printf("failed to delete hold keys from redis: %v", err)
	}
	var eventName string
	var email string
	req := `SELECT e.name, u.email FROM events e, users u WHERE e.id = $1 AND u.id = $2`
	queryErr := service.db.QueryRow(ctx, req, eventId, userId).Scan(&eventName, &email)
	if queryErr != nil {
		log.Printf("failed to query events: %v", err)
	}
	if publisher != nil {
		for _, event := range events {
			event.EventName = eventName
			event.UserEmail = email
			if pubErr := publisher.PublishTicketBooked(ctx, event); pubErr != nil {
				log.Printf("failed to publish event (booking_id=%d): %v", event.BookingId, pubErr)
			}
		}
	}

	return nil
}

func (service *Service) GetBookings(ctx context.Context, userId int64) ([]domain.BookingResponse, error) {
	req := `
		SELECT 
			b.id,
			COALESCE(e.name, 'Event'),
			COALESCE(e.room, 'Main Hall'),
			CONCAT('Row ', s.row_number, ' · Seat ', s.line_number) AS seat_info,
			COALESCE(e.price, 0),
			b.status,
			b.created_at
		FROM bookings b
		JOIN events e ON b.event_id = e.id
		JOIN seats s ON b.seat_id = s.id
		WHERE b.user_id = $1
		ORDER BY b.created_at DESC`

	rows, err := service.db.Query(ctx, req, userId)
	if err != nil {
		return nil, fmt.Errorf("Failed to get bookings: %w", err)
	}
	defer rows.Close()
	bookings := make([]domain.BookingResponse, 0)
	for rows.Next() {
		var booking domain.BookingResponse
		var createdAt time.Time
		if err = rows.Scan(&booking.ID, &booking.Event, &booking.Room, &booking.Seat, &booking.Price, &booking.Status, &createdAt); err != nil {
			return nil, fmt.Errorf("Failed to get bookings: %w", err)
		}
		booking.Date = createdAt.Format("Jan 02, 2006")
		bookings = append(bookings, booking)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("Failed to get bookings: %w", err)
	}
	return bookings, nil
}

func (service *Service) DeleteBooking(ctx context.Context, bookingId int64, userId int64) error {
	tx, err := service.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	req := `SELECT event_id, seat_id, status FROM bookings WHERE id = $1 AND user_id = $2 FOR UPDATE`
	row := tx.QueryRow(ctx, req, bookingId, userId)
	var seatId int64
	var eventId int64
	var currentStatus string
	err = row.Scan(&eventId, &seatId, &currentStatus)
	if err != nil {
		return fmt.Errorf("Failed to delete booking: %w", err)
	}
	if currentStatus == "cancelled" {
		return domain.ErrAlreadyCancelled
	}
	req = `UPDATE bookings SET status = $1 WHERE id = $2 AND user_id = $3 `
	_, err = tx.Exec(ctx, req, "cancelled", bookingId, userId)
	if err != nil {
		return fmt.Errorf("Failed to delete booking: %w", err)
	}
	req = `UPDATE seats SET status = $1 WHERE event_id = $2 AND id = $3 `
	_, err = tx.Exec(ctx, req, "available", eventId, seatId)
	if err != nil {
		return fmt.Errorf("Failed to delete booking: %w", err)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("Failed to delete booking: %w", err)
	}
	return nil
}

func (service *Service) HoldSeat(ctx context.Context, seats []domain.HoldSeat, eventID int64, userID int64) error {

	lockedSeats := make([]string, 0, len(seats))
	for _, seat := range seats {
		key := fmt.Sprintf("hold:event:%d:seat:%d-%d", eventID, seat.Row, seat.Column)
		ok, err := service.redisClient.SetNX(ctx, key, userID, time.Minute*5).Result()
		log.Printf("HOLD DEBUG: set key=%q for userId=%d", key, userID)
		if err != nil || !ok {
			if len(lockedSeats) > 0 {
				_ = service.redisClient.Del(ctx, lockedSeats...).Err()
			}
			if err != nil {
				return fmt.Errorf("failed to set holdSeat: %w", err)
			}
			return domain.ErrAlreadyHeld
		}
		lockedSeats = append(lockedSeats, key)
	}

	rollbackHolds := func() {
		if len(lockedSeats) > 0 {
			_ = service.redisClient.Del(ctx, lockedSeats...).Err()
		}
	}

	var eventExists bool
	err := service.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE id = $1)`, eventID).Scan(&eventExists)
	if err != nil {
		rollbackHolds()
		return fmt.Errorf("check event exists: %w", err)
	}
	if !eventExists {
		rollbackHolds()
		return domain.NotFound
	}
	for _, seat := range seats {
		var status string
		req := `SELECT status FROM seats WHERE  event_id = $1 AND row_number = $2 AND line_number = $3`
		err := service.db.QueryRow(ctx, req, eventID, seat.Row, seat.Column).Scan(&status)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			rollbackHolds()
			return fmt.Errorf("Failed to hold seat: %w", err)
		}
		if status == "booked" {
			rollbackHolds()
			return domain.ErrTicketBooked
		}

	}

	return nil
}

func (service *Service) ReleaseSeat(ctx context.Context, seats []domain.ReleaseSeat, eventID int64, userID int64) error {
	releaseSeats := make([]string, 0, len(seats))
	for _, seat := range seats {
		key := fmt.Sprintf("hold:event:%d:seat:%d-%d", eventID, seat.Row, seat.Column)
		id, err := service.redisClient.Get(ctx, key).Result()
		if errors.Is(err, redis.Nil) {
			return domain.NotFound
		}
		if err != nil {
			return fmt.Errorf("Failed to release holdSeat: %w", err)
		}
		idInt, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return fmt.Errorf("Failed to release holdSeat: %w", err)
		}
		if idInt != userID {
			return domain.ErrWrongUser
		}
		releaseSeats = append(releaseSeats, key)
	}
	if len(releaseSeats) > 0 {
		err := service.redisClient.Del(ctx, releaseSeats...).Err()
		if err != nil {
			return fmt.Errorf("Failed to release holdSeat: %w", err)
		}
	}

	return nil
}

func (service *Service) CheckInBookings(ctx context.Context, bookingID int64) error {
	query := `UPDATE bookings SET status = 'USED', updated_at = NOW() WHERE id = $1 AND LOWER(status) IN ('confirmed', 'booked')`
	resp, err := service.db.Exec(ctx, query, bookingID)
	if err != nil {
		return fmt.Errorf("Failed to check booking: %w", err)
	}

	rowsAffected := resp.RowsAffected()
	if rowsAffected == 0 {
		var currentStatus string
		req := `SELECT status FROM bookings WHERE id = $1`
		err = service.db.QueryRow(ctx, req, bookingID).Scan(&currentStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrBookingNotFound
		}
		if err != nil {
			return fmt.Errorf("Failed to check booking: %w", err)
		}
		if strings.ToLower(currentStatus) == "used" {
			return domain.ErrBookingAlreadyUsed
		}
		return domain.ErrBookingInvalidStatus
	}
	return nil
}
