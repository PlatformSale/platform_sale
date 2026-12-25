package company

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

const (
	MaxNameLength   = 255
	MaxDomainLength = hostname.MaxLength
)

type Company struct {
	ID        uuid.UUID
	Name      string
	Domain    string
	State     State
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
		State:     StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (c *Company) Transition(next State) error {
	nextState, err := c.State.Transition(next)
	if err != nil {
		return err
	}

	c.State = nextState
	return nil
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
	domain, err := hostname.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDomain, err)
	}

	return domain, nil
}
