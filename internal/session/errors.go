package session

import "errors"

var (
	ErrNotFound         = errors.New("session not found")
	ErrInvalidToken     = errors.New("invalid session token")
	ErrInvalidLink      = errors.New("invalid login link")
	ErrInvalidConfig    = errors.New("invalid session config")
	ErrInvalidCompanyID = errors.New("invalid session company id")
	ErrInvalidUserID    = errors.New("invalid session user id")
	ErrInvalidTokenHash = errors.New("invalid session token hash")
	ErrInvalidTTL       = errors.New("invalid session ttl")
	ErrExpired          = errors.New("session expired")
	ErrRevoked          = errors.New("session revoked")
	ErrNotPending       = errors.New("session is not pending")
)
