package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

const (
	apiKeysKeyIDKey         = "api_keys_key_id_key"
	apiKeysBusinessLineFKey = "api_keys_business_line_fkey"
)

type Repository struct {
	queries *Queries
}

func NewRepository(db DBTX) *Repository {
	return &Repository{
		queries: New(db),
	}
}

func (r *Repository) Create(ctx context.Context, k *apikey.Key) (*apikey.Key, error) {
	row, err := r.queries.CreateAPIKey(ctx, CreateAPIKeyParams{
		CompanyID:       k.CompanyID,
		Name:            k.Name,
		KeyID:           k.KeyID,
		SecretHash:      k.SecretHash,
		Scopes:          k.Scopes,
		CreatedByUserID: k.CreatedByUserID,
		CreatedAt:       k.CreatedAt,
		ExpiresAt:       timestamptzParam(k.ExpiresAt),
		BusinessLineID:  uuidParam(k.BusinessLineID),
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == pgerrcode.UniqueViolation &&
				pgErr.ConstraintName == apiKeysKeyIDKey {
				return nil, apikey.ErrKeyIDTaken
			}
			if pgErr.Code == pgerrcode.ForeignKeyViolation &&
				pgErr.ConstraintName == apiKeysBusinessLineFKey {
				return nil, apikey.ErrInvalidBusinessLineID
			}
		}

		return nil, fmt.Errorf("create api key: %w", err)
	}

	created := toDomain(row)
	return &created, nil
}

func (r *Repository) GetByIDAndCompany(ctx context.Context, id, companyID uuid.UUID) (*apikey.Key, error) {
	row, err := r.queries.GetAPIKeyByIDAndCompany(ctx, GetAPIKeyByIDAndCompanyParams{
		ID:        id,
		CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apikey.ErrNotFound
		}

		return nil, fmt.Errorf("get api key by id: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) GetByKeyIDAndCompany(ctx context.Context, keyID string, companyID uuid.UUID) (*apikey.Key, error) {
	row, err := r.queries.GetAPIKeyByKeyIDAndCompany(ctx, GetAPIKeyByKeyIDAndCompanyParams{
		KeyID:     keyID,
		CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apikey.ErrNotFound
		}

		return nil, fmt.Errorf("get api key by key id: %w", err)
	}

	result := toDomain(row)
	return &result, nil
}

func (r *Repository) ListByCompany(ctx context.Context, companyID uuid.UUID) ([]apikey.Key, error) {
	rows, err := r.queries.ListAPIKeysByCompany(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("list api keys by company: %w", err)
	}

	keys := make([]apikey.Key, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, toDomain(row))
	}

	return keys, nil
}

func (r *Repository) ListNamesByCompanyAndIDs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := r.queries.ListAPIKeyNamesByCompanyAndIDs(ctx, ListAPIKeyNamesByCompanyAndIDsParams{
		CompanyID: companyID,
		Ids:       ids,
	})
	if err != nil {
		return nil, fmt.Errorf("list api key names by company and ids: %w", err)
	}

	names := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.Name
	}

	return names, nil
}

func (r *Repository) Revoke(ctx context.Context, id, companyID uuid.UUID, now time.Time) (*apikey.Key, error) {
	row, err := r.queries.RevokeAPIKey(ctx, RevokeAPIKeyParams{
		RevokedAt: pgtype.Timestamptz{Time: now.UTC(), Valid: true},
		ID:        id,
		CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apikey.ErrNotFound
		}

		return nil, fmt.Errorf("revoke api key: %w", err)
	}

	revoked := toDomain(row)
	return &revoked, nil
}

func (r *Repository) UpdateLastUsed(ctx context.Context, id uuid.UUID, now time.Time) error {
	if err := r.queries.UpdateAPIKeyLastUsed(ctx, UpdateAPIKeyLastUsedParams{
		LastUsedAt: pgtype.Timestamptz{Time: now.UTC(), Valid: true},
		ID:         id,
	}); err != nil {
		return fmt.Errorf("update api key last used: %w", err)
	}

	return nil
}

func timestamptzParam(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

func timestamptzPtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}

	t := value.Time
	return &t
}

func uuidParam(value *uuid.UUID) pgtype.UUID {
	if value == nil {
		return pgtype.UUID{}
	}

	return pgtype.UUID{Bytes: *value, Valid: true}
}

func uuidPtr(value pgtype.UUID) *uuid.UUID {
	if !value.Valid {
		return nil
	}

	result := uuid.UUID(value.Bytes)
	return &result
}

func toDomain(row ApiKey) apikey.Key {
	return apikey.Key{
		ID:              row.ID,
		CompanyID:       row.CompanyID,
		Name:            row.Name,
		KeyID:           row.KeyID,
		SecretHash:      append([]byte(nil), row.SecretHash...),
		Scopes:          append([]string(nil), row.Scopes...),
		CreatedByUserID: row.CreatedByUserID,
		CreatedAt:       row.CreatedAt,
		ExpiresAt:       timestamptzPtr(row.ExpiresAt),
		RevokedAt:       timestamptzPtr(row.RevokedAt),
		LastUsedAt:      timestamptzPtr(row.LastUsedAt),
		BusinessLineID:  uuidPtr(row.BusinessLineID),
	}
}
