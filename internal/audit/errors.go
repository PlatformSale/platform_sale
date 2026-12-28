package audit

import "errors"

var (
	ErrInvalidActor      = errors.New("invalid audit actor")
	ErrInvalidEntry      = errors.New("invalid audit entry")
	ErrInvalidPagination = errors.New("invalid audit pagination")
	ErrInvalidFilter     = errors.New("invalid audit filter")
)
