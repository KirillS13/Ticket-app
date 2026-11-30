package main

import (
	"Ticket-app/internal/database"
	"Ticket-app/internal/handlers"
	"Ticket-app/internal/notifier"
	"Ticket-app/internal/queue"
	"Ticket-app/internal/services"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	qrpb "Ticket-app/pkg/pb/qr"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Application struct {
	server  *echo.Echo
	handler handlers.Handler
}

func main() {
	e := echo.New()
	_ = godotenv.Load(".env")
	secretKey := os.Getenv("JWT_SECRET_KEY")

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	address := ":" + port
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), os.Getenv("DB_HOST"), os.Getenv("DB_PORT"), os.Getenv("DB_NAME"))
	db, err := database.NewPostgresPool(context.Background(), dsn)
	if err != nil {
		e.Logger.Fatal(err)
	}
	defer db.Close()
	redisClient := redis.NewClient(&redis.Options{
		Addr:     os.Getenv("REDIS_ADDRESS"),
		Password: "",
		DB:       0,
		Protocol: 2,
	})
	userService := services.NewUserService(db, redisClient)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	rabbitURL := os.Getenv("RABBITMQ_URL")
	if rabbitURL == "" {
		rabbitURL = "amqp://guest:guest@localhost:5672/"
	}
	pub, err := queue.NewPublisher(rabbitURL, "ticket_notifications")
	if err != nil {
		e.Logger.Fatal(err)
	}
	defer pub.Close()
	rabbitConn, err := amqp091.Dial(rabbitURL)
	if err != nil {
		e.Logger.Fatal(err)
	}
	qrConn, err := grpc.NewClient("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		e.Logger.Fatal(err)
	}
	defer qrConn.Close()
	qrClient := qrpb.NewQRServiceClient(qrConn)
	ticketNotifier := notifier.NewTicketNotifier(qrClient, "localhost:1025", "tickets@ticketapp.local")
	consumer, err := queue.NewConsumer(rabbitConn, "ticket_notifications")
	if err != nil {
		e.Logger.Fatal(err)
	}
	defer consumer.Close(context.Background())
	go func() {
		if err := consumer.Start(ctx, ticketNotifier.HandleTicketBooked); err != nil {
			log.Printf("Error starting consumer for ticket_booked: %v", err)
		}
	}()
	h := handlers.Handler{
		Service:   userService,
		Publisher: pub,
	}

	app := Application{
		server:  e,
		handler: h,
	}
	go h.Service.StartWorker(ctx, 30*time.Second, 15*time.Minute)

	app.route(secretKey)
	go func() {
		if err = app.server.Start(address); err != nil && !errors.Is(err, http.ErrServerClosed) {
			e.Logger.Fatal("shutting down the server", err)
		}
	}()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err = app.server.Shutdown(shutdownCtx); err != nil {
		e.Logger.Fatal(err)
	}
}
