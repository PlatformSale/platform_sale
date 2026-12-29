package company

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/name"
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

func (l *BusinessLine) Rename(rawName string, now time.Time) error {
	normalizedName, err := NormalizeBusinessLineName(rawName)
	if err != nil {
		return err
	}
	if normalizedName == l.Name {
		return nil
	}

	l.Name = normalizedName
	l.UpdatedAt = now.UTC()
	return nil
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
	normalized, err := name.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidBusinessLineName, err)
	}

	return normalized, nil
}
