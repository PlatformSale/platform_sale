package registration

import "errors"

var (
	ErrInvalidToken  = errors.New("invalid confirmation token")
	ErrInvalidConfig = errors.New("invalid registration config")
)
