package user

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	platformemail "github.com/PlatformSale/platform_sale/internal/platform/email"
)

const (
	MaxEmailLength     = platformemail.MaxLength
	MaxLocalPartLength = platformemail.MaxLocalPartLength
)

type User struct {
	ID        uuid.UUID
	CompanyID uuid.UUID
	Email     string
	State     State
	CreatedAt time.Time
	UpdatedAt time.Time
}

func New(companyID uuid.UUID, email string, now time.Time) (*User, error) {
	if companyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}

	normalizedEmail, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &User{
		CompanyID: companyID,
		Email:     normalizedEmail,
		State:     StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (u *User) Transition(next State) error {
	nextState, err := u.State.Transition(next)
	if err != nil {
		return err
	}

	u.State = nextState
	return nil
}

func NormalizeEmail(raw string) (string, error) {
	normalized, err := platformemail.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidEmail, err)
	}

	return normalized, nil
}
