package user

import "errors"

var (
	ErrNotFound          = errors.New("user not found")
	ErrEmailTaken        = errors.New("user email already taken")
	ErrCompanyNotFound   = errors.New("company not found")
	ErrInvalidEmail      = errors.New("invalid user email")
	ErrInvalidCompanyID  = errors.New("invalid user company id")
	ErrInvalidState      = errors.New("invalid user state")
	ErrInvalidTransition = errors.New("invalid user state transition")
	ErrStateConflict     = errors.New("user state changed concurrently")
	ErrInvalidPagination = errors.New("invalid user pagination")
)
