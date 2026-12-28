package company

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

type BusinessLine struct {
	ID        uuid.UUID
	CompanyID uuid.UUID
	Name      string
	State     BusinessLineState
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewBusinessLine(companyID uuid.UUID, name string, now time.Time) (*BusinessLine, error) {
	normalizedName, err := NormalizeBusinessLineName(name)
	if err != nil {
		return nil, err
	}

	now = now.UTC()

	return &BusinessLine{
		CompanyID: companyID,
		Name:      normalizedName,
		State:     BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (l *BusinessLine) Transition(next BusinessLineState) error {
	nextState, err := l.State.Transition(next)
	if err != nil {
		return err
	}

	l.State = nextState
	return nil
}

func NormalizeBusinessLineName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidBusinessLineName)
	}
	if !utf8.ValidString(name) {
		return "", fmt.Errorf("%w: must be valid UTF-8", ErrInvalidBusinessLineName)
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalidBusinessLineName, MaxNameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: must not contain control characters", ErrInvalidBusinessLineName)
		}
	}

	return name, nil
}
