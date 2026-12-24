package company

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/net/idna"
)

const (
	MaxNameLength   = 255
	MaxDomainLength = 253
)

type Company struct {
	ID        uuid.UUID
	Name      string
	Domain    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func New(name, domain string, now time.Time) (*Company, error) {
	normalizedName, err := NormalizeName(name)
	if err != nil {
		return nil, err
	}

	normalizedDomain, err := NormalizeDomain(domain)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &Company{
		Name:      normalizedName,
		Domain:    normalizedDomain,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func NormalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidName)
	}
	if !utf8.ValidString(name) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalidName)
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalidName, MaxNameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: must not contain control characters", ErrInvalidName)
		}
	}

	return name, nil
}

func NormalizeDomain(raw string) (string, error) {
	domain := strings.TrimSpace(raw)
	domain = strings.TrimSuffix(domain, ".")
	domain = strings.ToLower(domain)
	if domain == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidDomain)
	}
	if strings.ContainsAny(domain, " \t\r\n/:?#@") {
		return "", fmt.Errorf("%w: must be a host name without scheme, port or path", ErrInvalidDomain)
	}

	ascii, err := idna.Lookup.ToASCII(domain)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDomain, err)
	}
	if len(ascii) > MaxDomainLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalidDomain, MaxDomainLength)
	}
	if !isValidHostname(ascii) {
		return "", fmt.Errorf("%w: %q is not a valid host name", ErrInvalidDomain, raw)
	}

	return ascii, nil
}

func isValidHostname(host string) bool {
	if len(host) == 0 || len(host) > MaxDomainLength {
		return false
	}

	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			isLetter := c >= 'a' && c <= 'z'
			isDigit := c >= '0' && c <= '9'
			if !isLetter && !isDigit && c != '-' {
				return false
			}
		}
	}

	return true
}
