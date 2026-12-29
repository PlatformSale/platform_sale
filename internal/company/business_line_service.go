package company

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

type BusinessLineRepository interface {
	CreateBusinessLine(ctx context.Context, l BusinessLine) (*BusinessLine, error)
	GetBusinessLineByIDForCompany(ctx context.Context, id, companyID uuid.UUID) (*BusinessLine, error)
	ListBusinessLinesByCompany(ctx context.Context, companyID uuid.UUID) ([]BusinessLine, error)
	UpdateBusinessLineName(ctx context.Context, l BusinessLine, expectedUpdatedAt *time.Time) (*BusinessLine, error)
	UpdateBusinessLineState(ctx context.Context, id, companyID uuid.UUID, currentState, nextState BusinessLineState, updatedAt time.Time) (*BusinessLine, error)
	LockActiveBusinessLinesByCompany(ctx context.Context, companyID uuid.UUID) ([]uuid.UUID, error)
}

type AuditRecorder interface {
	Create(ctx context.Context, e *audit.Entry) (*audit.Entry, error)
}

type BusinessLineRepositories struct {
	BusinessLines BusinessLineRepository
	Audit         AuditRecorder
}

type BusinessLineTransactor interface {
	WithinTx(ctx context.Context, fn func(repos BusinessLineRepositories) error) error
}

type BusinessLineService struct {
	repository BusinessLineRepository
	transactor BusinessLineTransactor
	now        func() time.Time
}

func NewBusinessLineService(
	repository BusinessLineRepository,
	transactor BusinessLineTransactor,
	now func() time.Time,
) *BusinessLineService {
	if now == nil {
		now = time.Now
	}

	return &BusinessLineService{
		repository: repository,
		transactor: transactor,
		now:        now,
	}
}

func (s *BusinessLineService) ListBusinessLines(ctx context.Context, companyID uuid.UUID) ([]BusinessLine, error) {
	return s.repository.ListBusinessLinesByCompany(ctx, companyID)
}

func (s *BusinessLineService) CreateBusinessLine(
	ctx context.Context,
	actor audit.Actor,
	companyID uuid.UUID,
	name string,
) (*BusinessLine, error) {
	var created *BusinessLine

	err := s.transactor.WithinTx(ctx, func(repos BusinessLineRepositories) error {
		line, err := NewBusinessLine(companyID, name, s.now())
		if err != nil {
			return err
		}

		created, err = repos.BusinessLines.CreateBusinessLine(ctx, *line)
		if err != nil {
			return err
		}

		entry, err := newBusinessLineAuditEntry(
			created,
			actor,
			audit.ActionBusinessLineCreated,
			map[string][2]any{
				"name":  [2]any{nil, created.Name},
				"state": [2]any{nil, string(created.State)},
			},
			created.CreatedAt,
		)
		if err != nil {
			return err
		}

		return recordBusinessLineAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (s *BusinessLineService) UpdateBusinessLineName(
	ctx context.Context,
	actor audit.Actor,
	companyID, id uuid.UUID,
	name string,
	expectedUpdatedAt *time.Time,
) (*BusinessLine, error) {
	var updated *BusinessLine

	err := s.transactor.WithinTx(ctx, func(repos BusinessLineRepositories) error {
		current, err := repos.BusinessLines.GetBusinessLineByIDForCompany(ctx, id, companyID)
		if err != nil {
			return err
		}

		before := *current
		if err := current.Rename(name, s.now()); err != nil {
			return err
		}
		if current.Name == before.Name && expectedUpdatedAt == nil {
			updated = current
			return nil
		}

		updated, err = repos.BusinessLines.UpdateBusinessLineName(ctx, *current, expectedUpdatedAt)
		if err != nil {
			return err
		}

		if updated.Name == before.Name {
			return nil
		}

		entry, err := newBusinessLineAuditEntry(
			updated,
			actor,
			audit.ActionBusinessLineUpdated,
			map[string][2]any{
				"name": [2]any{before.Name, updated.Name},
			},
			updated.UpdatedAt,
		)
		if err != nil {
			return err
		}

		return recordBusinessLineAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *BusinessLineService) TransitionBusinessLineState(
	ctx context.Context,
	actor audit.Actor,
	companyID, id uuid.UUID,
	next BusinessLineState,
) (*BusinessLine, error) {
	var updated *BusinessLine

	err := s.transactor.WithinTx(ctx, func(repos BusinessLineRepositories) error {
		activeIDs, err := repos.BusinessLines.LockActiveBusinessLinesByCompany(ctx, companyID)
		if err != nil {
			return err
		}

		current, err := repos.BusinessLines.GetBusinessLineByIDForCompany(ctx, id, companyID)
		if err != nil {
			return err
		}

		currentState := current.State
		if err := current.Transition(next); err != nil {
			return err
		}
		if currentState == BusinessLineStateActive &&
			current.State == BusinessLineStateArchived &&
			len(activeIDs) <= 1 {
			return ErrLastActiveBusinessLine
		}

		current.UpdatedAt = s.now().UTC()

		updated, err = repos.BusinessLines.UpdateBusinessLineState(
			ctx,
			current.ID,
			companyID,
			currentState,
			current.State,
			current.UpdatedAt,
		)
		if err != nil {
			return err
		}

		entry, err := newBusinessLineAuditEntry(
			updated,
			actor,
			audit.ActionBusinessLineStateChanged,
			map[string][2]any{
				"state": [2]any{string(currentState), string(updated.State)},
			},
			updated.UpdatedAt,
		)
		if err != nil {
			return err
		}

		return recordBusinessLineAudit(ctx, repos.Audit, entry)
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func newBusinessLineAuditEntry(
	l *BusinessLine,
	actor audit.Actor,
	action string,
	changes map[string][2]any,
	createdAt time.Time,
) (*audit.Entry, error) {
	raw, err := json.Marshal(changes)
	if err != nil {
		return nil, fmt.Errorf("marshal audit changes: %w", err)
	}

	return &audit.Entry{
		CompanyID:      l.CompanyID,
		Actor:          actor,
		RootEntityType: audit.EntityTypeCompany,
		RootEntityID:   l.CompanyID,
		EntityType:     audit.EntityTypeBusinessLine,
		EntityID:       l.ID,
		Action:         action,
		Changes:        audit.NormalizeChanges(raw),
		CreatedAt:      createdAt,
	}, nil
}

func recordBusinessLineAudit(ctx context.Context, recorder AuditRecorder, entry *audit.Entry) error {
	if entry == nil {
		return nil
	}

	if _, err := recorder.Create(ctx, entry); err != nil {
		return fmt.Errorf("record audit entry: %w", err)
	}

	return nil
}
