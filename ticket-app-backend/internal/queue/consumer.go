package queue

import (
	"Ticket-app/internal/domain"
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/rabbitmq/amqp091-go"
)

type Consumer struct {
	conn      *amqp091.Connection
	ch        *amqp091.Channel
	queueName string
}

func NewConsumer(conn *amqp091.Connection, queueName string) (*Consumer, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}
	if _, err = ch.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, err
	}
	_ = ch.Qos(1, 0, false)
	return &Consumer{conn, ch, queueName}, nil
}

func (consumer *Consumer) Start(ctx context.Context, handler func(ctx context.Context, event domain.TicketBookedEvent) error) error {
	msgs, err := consumer.ch.Consume(consumer.queueName, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context canceled")
		case msg, ok := <-msgs:
			if !ok {
				return fmt.Errorf("channel closed")
			}
			var event domain.TicketBookedEvent
			if err = json.Unmarshal(msg.Body, &event); err != nil {
				log.Printf("Error unmarshalling ticket booked event: %v", err)
				_ = msg.Nack(false, false)
				continue
			}
			if err = handler(ctx, event); err != nil {
				log.Printf("Error processing ticket booked event: %v", err)
				_ = msg.Nack(false, true)
				continue
			}
			if err = msg.Ack(false); err != nil {
				log.Printf("Error acknowledging message: %v", err)
			}
		}
	}
}

func (consumer *Consumer) Close(ctx context.Context) error {
	err := consumer.ch.Close()
	if err != nil {
		return err
	}
	return consumer.conn.Close()
}
