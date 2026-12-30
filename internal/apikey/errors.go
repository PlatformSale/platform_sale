package apikey

import "errors"

var (
	ErrInvalidName           = errors.New("invalid api key name")
	ErrInvalidScopes         = errors.New("invalid api key scopes")
	ErrInvalidExpiry         = errors.New("invalid api key expiry")
	ErrInvalidBusinessLineID = errors.New("invalid api key business line")
	ErrInvalidToken          = errors.New("invalid api key token")
	ErrInvalidActor          = errors.New("invalid api key actor")
	ErrInvalidConfig         = errors.New("invalid api key config")
	ErrNotFound              = errors.New("api key not found")
	ErrKeyIDTaken            = errors.New("api key id already exists")
)
