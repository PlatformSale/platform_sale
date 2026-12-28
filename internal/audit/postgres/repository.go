package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/platform/pagination"
)

type Repository struct {
	queries *Queries
}

func NewRepository(db DBTX) *Repository {
	return &Repository{
		queries: New(db),
	}
}

func (r *Repository) Create(ctx context.Context, e *audit.Entry) (*audit.Entry, error) {
	if e == nil {
		return nil, errors.New("audit entry is required")
	}
	if err := e.Validate(); err != nil {
		return nil, err
	}

	row, err := r.queries.CreateAuditEntry(ctx, CreateAuditEntryParams{
		CompanyID:      e.CompanyID,
		ActorType:      string(e.Actor.Type),
		ActorID:        actorIDParam(e.Actor),
		RootEntityType: e.RootEntityType,
		RootEntityID:   e.RootEntityID,
		EntityType:     e.EntityType,
		EntityID:       e.EntityID,
		Action:         e.Action,
		Changes:        []byte(audit.NormalizeChanges(e.Changes)),
		CreatedAt:      e.CreatedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("create audit entry: %w", err)
	}

	created := toDomain(row)
	return &created, nil
}

func (r *Repository) List(ctx context.Context, companyID uuid.UUID, filter audit.Filter, limit, offset int) ([]audit.Entry, error) {
	if err := filter.Validate(); err != nil {
		return nil, err
	}
	if err := pagination.Validate(limit, offset); err != nil {
		return nil, fmt.Errorf("%w: %v", audit.ErrInvalidPagination, err)
	}

	rootType, rootID, entityType, entityID := filterParams(filter)
	rows, err := r.queries.ListAuditEntries(ctx, ListAuditEntriesParams{
		CompanyID:      companyID,
		RootEntityType: rootType,
		RootEntityID:   rootID,
		EntityType:     entityType,
		EntityID:       entityID,
		Limit:          int32(limit),
		Offset:         int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list audit entries: %w", err)
	}

	entries := make([]audit.Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, toDomain(row))
	}

	return entries, nil
}

func (r *Repository) Count(ctx context.Context, companyID uuid.UUID, filter audit.Filter) (int64, error) {
	if err := filter.Validate(); err != nil {
		return 0, err
	}

	rootType, rootID, entityType, entityID := filterParams(filter)
	count, err := r.queries.CountAuditEntries(ctx, CountAuditEntriesParams{
		CompanyID:      companyID,
		RootEntityType: rootType,
		RootEntityID:   rootID,
		EntityType:     entityType,
		EntityID:       entityID,
	})
	if err != nil {
		return 0, fmt.Errorf("count audit entries: %w", err)
	}

	return count, nil
}

func filterParams(filter audit.Filter) (pgtype.Text, pgtype.UUID, pgtype.Text, pgtype.UUID) {
	var rootType, entityType pgtype.Text
	var rootID, entityID pgtype.UUID

	if filter.Root != nil {
		rootType = pgtype.Text{String: filter.Root.Type, Valid: true}
		rootID = pgtype.UUID{Bytes: filter.Root.ID, Valid: true}
	}
	if filter.Entity != nil {
		entityType = pgtype.Text{String: filter.Entity.Type, Valid: true}
		entityID = pgtype.UUID{Bytes: filter.Entity.ID, Valid: true}
	}

	return rootType, rootID, entityType, entityID
}

func actorIDParam(actor audit.Actor) pgtype.Text {
	if actor.Type == audit.ActorTypeSystem || actor.ID == "" {
		return pgtype.Text{}
	}

	return pgtype.Text{String: actor.ID, Valid: true}
}

func toDomain(row AuditLog) audit.Entry {
	actor := audit.Actor{
		Type: audit.ActorType(row.ActorType),
	}
	if row.ActorID.Valid {
		actor.ID = row.ActorID.String
	}

	return audit.Entry{
		ID:             row.ID,
		CompanyID:      row.CompanyID,
		Actor:          actor,
		RootEntityType: row.RootEntityType,
		RootEntityID:   row.RootEntityID,
		EntityType:     row.EntityType,
		EntityID:       row.EntityID,
		Action:         row.Action,
		Changes:        audit.NormalizeChanges(row.Changes),
		CreatedAt:      row.CreatedAt,
	}
}
