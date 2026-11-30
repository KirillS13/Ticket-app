package services

import (
	"Ticket-app/internal/domain"
	"context"
	"fmt"
	"strings"
)

func (service *Service) GetAllEvents(ctx context.Context) ([]domain.Event, error) {
	req := `SELECT id, name, room, price, start_time FROM events`
	query, err := service.db.Query(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("GetAllEvents: %v", err)
	}
	var events []domain.Event
	defer query.Close()
	for query.Next() {
		var event domain.Event
		if err = query.Scan(&event.Id, &event.Name, &event.Room, &event.Price, &event.StartTime); err != nil {
			return nil, fmt.Errorf("error scanning events: %w", err)
		}
		events = append(events, event)
	}
	if err = query.Err(); err != nil {
		return nil, fmt.Errorf("GetAllEvents: %v", err)
	}
	return events, nil
}

func (service *Service) GetSeatsByEventID(ctx context.Context, id int) ([]string, error) {
	req := `SELECT id, row_number, line_number, status FROM seats WHERE event_id = $1 AND status IN ('booked')`
	query, err := service.db.Query(ctx, req, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get seats by event id: %v", err)
	}
	defer query.Close()
	occupiedSet := make(map[string]struct{})
	for query.Next() {
		var seat domain.Seat
		if err = query.Scan(&seat.Id, &seat.RowNumber, &seat.LineNumber, &seat.Status); err != nil {
			return nil, fmt.Errorf("error scanning seat: %v", err)
		}
		occupiedSet[fmt.Sprintf("%d-%d", seat.RowNumber, seat.LineNumber)] = struct{}{}
	}
	if err = query.Err(); err != nil {
		return nil, fmt.Errorf("error getting seats: %v", err)
	}

	prefix := fmt.Sprintf("hold:event:%d:seat:", id)
	iter := service.redisClient.Scan(ctx, 0, prefix+"*", 0).Iterator()
	for iter.Next(ctx) {
		seatCoord := strings.TrimPrefix(iter.Val(), prefix)
		occupiedSet[seatCoord] = struct{}{}
	}
	if err = iter.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate over seats: %w", err)
	}

	occupiedSeats := make([]string, 0, len(occupiedSet))
	for occupied := range occupiedSet {
		occupiedSeats = append(occupiedSeats, occupied)
	}

	return occupiedSeats, nil
}
