package domain

import "errors"

var (
	ErrTicketBooked         = errors.New("Ticket is already booked")
	ErrAlreadyCancelled     = errors.New("Ticket is already cancelled")
	ErrAlreadyHeld          = errors.New("Seat is already held")
	NotFound                = errors.New("Seat not found")
	ErrWrongUser            = errors.New("Wrong user")
	ErrBookingNotFound      = errors.New("booking not found")
	ErrBookingAlreadyUsed   = errors.New("ticket has already been used")
	ErrBookingInvalidStatus = errors.New("booking is cancelled or not confirmed")
)
