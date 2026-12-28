package company

import "errors"

var (
	ErrInvalidBusinessLineName       = errors.New("invalid business line name")
	ErrInvalidBusinessLineState      = errors.New("invalid business line state")
	ErrInvalidBusinessLineTransition = errors.New("invalid business line state transition")
	ErrBusinessLineNotFound          = errors.New("business line not found")
	ErrBusinessLineStateConflict     = errors.New("business line state changed concurrently")
)
