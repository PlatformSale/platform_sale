package apikey

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/name"
)

const MaxNameLength = 100

type State string

const (
	StateActive  State = "active"
	StateRevoked State = "revoked"
	StateExpired State = "expired"
)

type Key struct {
	ID              uuid.UUID
	CompanyID       uuid.UUID
	Name            string
	KeyID           string
	SecretHash      []byte
	Scopes          []string
	CreatedByUserID uuid.UUID
	CreatedAt       time.Time
	ExpiresAt       *time.Time
	RevokedAt       *time.Time
	LastUsedAt      *time.Time
	BusinessLineID  *uuid.UUID
}

func NormalizeName(raw string) (string, error) {
	normalized, err := name.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidName, err)
	}
	if utf8.RuneCountInString(normalized) > MaxNameLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalidName, MaxNameLength)
	}

	return normalized, nil
}

func (k *Key) KeyPrefix() string {
	return KeyPrefix(k.KeyID)
}

func (k *Key) State(now time.Time) State {
	if k.RevokedAt != nil {
		return StateRevoked
	}
	if k.ExpiresAt != nil && !now.UTC().Before(*k.ExpiresAt) {
		return StateExpired
	}

	return StateActive
}

func (k *Key) IsActive(now time.Time) bool {
	return k.State(now) == StateActive
}

func (k *Key) HasScope(scope string) bool {
	for _, existing := range k.Scopes {
		if existing == scope {
			return true
		}
	}

	return false
}
