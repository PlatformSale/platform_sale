// Package email validates and normalizes email addresses that are shared
// across aggregates.
package email

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

const (
	MaxLength          = 254
	MaxLocalPartLength = 64
)

var ErrInvalid = errors.New("invalid email")

func Normalize(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalid)
	}
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalid)
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("%w: must not contain whitespace or control characters", ErrInvalid)
		}
	}

	at := strings.LastIndexByte(value, '@')
	if at <= 0 || at == len(value)-1 {
		return "", fmt.Errorf("%w: must contain a single local part and domain", ErrInvalid)
	}

	local, domain := value[:at], value[at+1:]
	if len(local) > MaxLocalPartLength {
		return "", fmt.Errorf("%w: local part must be at most %d bytes", ErrInvalid, MaxLocalPartLength)
	}

	normalizedDomain, err := hostname.Normalize(domain)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	normalized := local + "@" + normalizedDomain
	if len(normalized) > MaxLength {
		return "", fmt.Errorf("%w: must be at most %d bytes", ErrInvalid, MaxLength)
	}

	address, err := mail.ParseAddress(normalized)
	if err != nil || address.Name != "" || address.Address != normalized {
		return "", fmt.Errorf("%w: %q is not a valid email address", ErrInvalid, raw)
	}

	return normalized, nil
}
