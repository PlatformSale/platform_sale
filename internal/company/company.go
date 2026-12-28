package company

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
	platformname "github.com/PlatformSale/platform_sale/internal/platform/name"
)

const (
	MaxNameLength   = platformname.MaxLength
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
	normalized, err := platformname.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidName, err)
	}

	return normalized, nil
}

func NormalizeDomain(raw string) (string, error) {
	domain, err := hostname.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDomain, err)
	}

	return domain, nil
}
