package main

import (
	"Ticket-app/internal/middlewares"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func (app Application) route(jwtSecret string) {

	app.server.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"http://localhost:3001", "http://localhost:5173"},
		AllowMethods: []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Content-Type", "Authorization"},
	}))
	app.server.Use(middlewares.HTTPMetricsMiddleware())
	app.server.GET("/", app.handler.HealthCheck)
	app.server.POST("/register", app.handler.Registration)
	app.server.POST("/login", app.handler.Login)
	app.server.GET("/events", app.handler.ShowEvents)
	app.server.GET("/events/:id/seats", app.handler.ShowSeats)
	app.server.GET("/metrics", echo.WrapHandler(promhttp.Handler()))

	protected := app.server.Group("")
	protected.Use(middlewares.JwtAuthMiddleware(jwtSecret))
	protected.POST("/bookings", app.handler.BookingHandler)
	protected.GET("/bookings/me", app.handler.CheckBookings)
	protected.DELETE("/bookings/cancel", app.handler.CancelBooking)
	protected.POST("/events/create", app.handler.CreateEvent)
	protected.POST("/events/:id/hold", app.handler.HoldSeat)
	protected.POST("/events/:id/release", app.handler.ReleaseSeats)
	protected.POST("/bookings/checkin", app.handler.CheckIn)
}
