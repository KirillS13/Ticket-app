package handlers

import (
	"Ticket-app/internal/domain"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

func (h *Handler) BookingHandler(c echo.Context) error {
	userId, ok := c.Get("user_id").(int64)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "User Not Authorized"})
	}
	payload := new(domain.BookingRequest)
	if err := c.Bind(payload); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if payload.EventId <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid or missing event_id"})
	}
	if len(payload.Seats) == 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "No seats selected"})
	}
	fmt.Printf("DEBUG BookingHandler: userId=%d, eventId=%d, seats=%+v\n", userId, payload.EventId, payload.Seats)
	err := h.Service.BookTicket(c.Request().Context(), userId, payload.EventId, payload.Seats, h.Publisher)
	if err != nil {
		if errors.Is(err, domain.ErrTicketBooked) {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		if errors.Is(err, domain.NotFound) {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		if errors.Is(err, domain.ErrWrongUser) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{
		"message": "Booking Successful",
	})
}

func (h *Handler) CheckBookings(c echo.Context) error {
	userId, ok := c.Get("user_id").(int64)
	if !ok {
		return c.JSON(http.StatusUnauthorized, "User Not Authorized")
	}

	bookings, err := h.Service.GetBookings(c.Request().Context(), userId)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, bookings)
}

func (h *Handler) CancelBooking(c echo.Context) error {
	userId, ok := c.Get("user_id").(int64)
	if !ok {
		return c.JSON(http.StatusUnauthorized, "User Not Authorized")
	}
	payload := new(domain.CancelBookingRequest)
	if err := c.Bind(payload); err != nil {
		return c.JSON(http.StatusBadRequest, err.Error())
	}
	err := h.Service.DeleteBooking(c.Request().Context(), payload.BookingId, userId)
	if err != nil {
		if errors.Is(err, domain.ErrAlreadyCancelled) {
			return c.JSON(http.StatusBadRequest, err.Error())
		}
		return c.JSON(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, map[string]string{
		"message": "Booking has been deleted successfully",
	})
}

func (h *Handler) HoldSeat(c echo.Context) error {
	userID, ok := c.Get("user_id").(int64)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{
			"error": "User Not Authorized"})
	}
	eventID := c.Param("id")
	eventIdInt, err := strconv.ParseInt(eventID, 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": err.Error()})
	}

	payload := new(domain.HoldRequest)
	if err = c.Bind(payload); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": err.Error()})
	}

	if len(payload.Seats) == 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "No seats selected"})
	}
	err = h.Service.HoldSeat(c.Request().Context(), payload.Seats, eventIdInt, userID)
	if err != nil {
		if errors.Is(err, domain.ErrAlreadyHeld) || errors.Is(err, domain.ErrTicketBooked) {
			return c.JSON(http.StatusConflict, map[string]string{
				"error": err.Error()})
		}
		if errors.Is(err, domain.NotFound) {
			return c.JSON(http.StatusNotFound, map[string]string{
				"error": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{
		"success": "Seat has been held successfully",
	})
}

func (h *Handler) ReleaseSeats(c echo.Context) error {
	userId, ok := c.Get("user_id").(int64)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{
			"error": "User Not Authorized"})
	}
	eventID := c.Param("id")
	eventIdInt, err := strconv.ParseInt(eventID, 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	payload := new(domain.ReleaseRequest)
	if err = c.Bind(payload); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": err.Error()})
	}

	if len(payload.Seats) == 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "No seats selected"})
	}
	err = h.Service.ReleaseSeat(c.Request().Context(), payload.Seats, eventIdInt, userId)
	if err != nil {
		if errors.Is(err, domain.NotFound) {
			return c.JSON(http.StatusNotFound, map[string]string{
				"error": err.Error(),
			})
		}
		if errors.Is(err, domain.ErrWrongUser) {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{
		"success": "Seat has been released successfully",
	})
}

func (h *Handler) CheckIn(c echo.Context) error {
	payload := new(domain.CheckInRequest)
	if err := c.Bind(payload); err != nil || payload.BookingID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "invalid booking_id",
		})
	}

	err := h.Service.CheckInBookings(c.Request().Context(), payload.BookingID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrBookingNotFound):
			return c.JSON(http.StatusNotFound, map[string]string{
				"error": err.Error(),
			})
		case errors.Is(err, domain.ErrBookingAlreadyUsed):
			return c.JSON(http.StatusConflict, map[string]string{
				"error": err.Error(),
			})
		case errors.Is(err, domain.ErrBookingInvalidStatus):
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
		default:
			c.Logger().Error(err)
			return c.JSON(http.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}
	}

	return c.JSON(http.StatusOK, map[string]string{
		"message": "check-in successful",
	})
}
