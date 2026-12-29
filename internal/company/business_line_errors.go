package company

import "errors"

var (
	ErrInvalidBusinessLineName       = errors.New("invalid business line name")
	ErrInvalidBusinessLineState      = errors.New("invalid business line state")
	ErrInvalidBusinessLineTransition = errors.New("invalid business line state transition")
	ErrBusinessLineNotFound          = errors.New("business line not found")
	ErrBusinessLineNameTaken         = errors.New("business line name already taken")
	ErrBusinessLineUpdateConflict    = errors.New("business line changed concurrently")
	ErrBusinessLineStateConflict     = errors.New("business line state changed concurrently")
	ErrLastActiveBusinessLine        = errors.New("last active business line cannot be archived")
)
