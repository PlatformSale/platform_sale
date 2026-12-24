package user

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

const (
	MaxEmailLength     = 254
	MaxLocalPartLength = 64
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
		State:     StateInactive,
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
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidEmail)
	}
	if !utf8.ValidString(email) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalidEmail)
	}
	for _, r := range email {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("%w: must not contain whitespace or control characters", ErrInvalidEmail)
		}
	}

	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return "", fmt.Errorf("%w: must contain a single local part and domain", ErrInvalidEmail)
	}

	local, domain := email[:at], email[at+1:]
	if len(local) > MaxLocalPartLength {
		return "", fmt.Errorf("%w: local part must be at most %d bytes", ErrInvalidEmail, MaxLocalPartLength)
	}

	normalizedDomain, err := hostname.Normalize(domain)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidEmail, err)
	}

	normalized := local + "@" + normalizedDomain
	if len(normalized) > MaxEmailLength {
		return "", fmt.Errorf("%w: must be at most %d bytes", ErrInvalidEmail, MaxEmailLength)
	}

	address, err := mail.ParseAddress(normalized)
	if err != nil || address.Name != "" || address.Address != normalized {
		return "", fmt.Errorf("%w: %q is not a valid email address", ErrInvalidEmail, raw)
	}

	return normalized, nil
}
