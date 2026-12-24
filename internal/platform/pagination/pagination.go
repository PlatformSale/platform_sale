package pagination

import (
	"errors"
	"fmt"
	"math"
)

var ErrInvalid = errors.New("invalid pagination")

func Validate(limit, offset int) error {
	if limit <= 0 {
		return fmt.Errorf("%w: limit must be positive", ErrInvalid)
	}
	if offset < 0 {
		return fmt.Errorf("%w: offset must not be negative", ErrInvalid)
	}
	if int64(limit) > math.MaxInt32 {
		return fmt.Errorf("%w: limit must be at most %d", ErrInvalid, math.MaxInt32)
	}
	if int64(offset) > math.MaxInt32 {
		return fmt.Errorf("%w: offset must be at most %d", ErrInvalid, math.MaxInt32)
	}

	return nil
}
