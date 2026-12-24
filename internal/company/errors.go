package company

import "errors"

var (
	ErrNotFound          = errors.New("company not found")
	ErrDomainTaken       = errors.New("company domain already taken")
	ErrInvalidName       = errors.New("invalid company name")
	ErrInvalidDomain     = errors.New("invalid company domain")
	ErrInvalidPagination = errors.New("invalid company pagination")
)
