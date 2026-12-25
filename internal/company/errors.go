package company

import "errors"

var (
	ErrNotFound          = errors.New("company not found")
	ErrDomainTaken       = errors.New("company domain already taken")
	ErrSubdomainReserved = errors.New("company subdomain is reserved")
	ErrInvalidName       = errors.New("invalid company name")
	ErrInvalidDomain     = errors.New("invalid company domain")
	ErrInvalidState      = errors.New("invalid company state")
	ErrInvalidTransition = errors.New("invalid company state transition")
	ErrStateConflict     = errors.New("company state changed concurrently")
	ErrInvalidPagination = errors.New("invalid company pagination")
)
