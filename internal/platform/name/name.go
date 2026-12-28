// Package name validates and normalizes name-like text fields that are
// shared across aggregates.
package name

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxLength = 255

var ErrInvalid = errors.New("invalid name")

func Normalize(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalid)
	}
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalid)
	}
	if utf8.RuneCountInString(value) > MaxLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalid, MaxLength)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: must not contain control characters", ErrInvalid)
		}
	}

	return value, nil
}
