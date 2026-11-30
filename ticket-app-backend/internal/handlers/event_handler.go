package handlers

import (
	"Ticket-app/internal/domain"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

func (h *Handler) ShowEvents(c echo.Context) error {
	events, err := h.Service.GetAllEvents(c.Request().Context())
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	if events == nil {
		events = make([]domain.Event, 0)
	}
	return c.JSON(http.StatusOK, events)
}

func (h *Handler) ShowSeats(c echo.Context) error {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	seats, err := h.Service.GetSeatsByEventID(c.Request().Context(), id)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, seats)
}
