package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PlatformSale/platform_sale/internal/session"
)

type Repository struct {
	queries *Queries
}

func NewRepository(db DBTX) *Repository {
	return &Repository{
		queries: New(db),
	}
}

func (r *Repository) CreatePending(ctx context.Context, s session.Session) (*session.Session, error) {
	row, err := r.queries.CreateSession(ctx, CreateSessionParams{
		UserID:     s.UserID,
		CompanyID:  s.CompanyID,
		TokenHash:  s.TokenHash,
		CreatedAt:  s.CreatedAt,
		LastSeenAt: s.LastSeenAt,
		ExpiresAt:  s.ExpiresAt,
		Ip:         optionalAddr(s.IP),
		UserAgent:  optionalText(s.UserAgent),
	})
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	created := toDomain(
		row.ID,
		row.UserID,
		row.CompanyID,
		row.TokenHash,
		row.CreatedAt,
		row.ActivatedAt,
		row.LastSeenAt,
		row.ExpiresAt,
		row.RevokedAt,
		row.Ip,
		row.UserAgent,
	)
	return &created, nil
}

func (r *Repository) GetByTokenHash(ctx context.Context, companyID uuid.UUID, tokenHash []byte) (*session.Session, error) {
	row, err := r.queries.GetSessionByTokenHash(ctx, GetSessionByTokenHashParams{
		TokenHash: tokenHash,
		CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, session.ErrNotFound
		}

		return nil, fmt.Errorf("get session by token hash: %w", err)
	}

	result := toDomain(
		row.ID,
		row.UserID,
		row.CompanyID,
		row.TokenHash,
		row.CreatedAt,
		row.ActivatedAt,
		row.LastSeenAt,
		row.ExpiresAt,
		row.RevokedAt,
		row.Ip,
		row.UserAgent,
	)
	return &result, nil
}

func (r *Repository) Activate(ctx context.Context, companyID uuid.UUID, linkTokenHash, newTokenHash []byte, now time.Time, expiresAt time.Time) (*session.Session, error) {
	row, err := r.queries.ActivateSession(ctx, ActivateSessionParams{
		NewTokenHash:  newTokenHash,
		ActivatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
		LastSeenAt:    now,
		ExpiresAt:     expiresAt,
		LinkTokenHash: linkTokenHash,
		CompanyID:     companyID,
		Now:           now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, session.ErrNotFound
		}

		return nil, fmt.Errorf("activate session: %w", err)
	}

	activated := toDomain(
		row.ID,
		row.UserID,
		row.CompanyID,
		row.TokenHash,
		row.CreatedAt,
		row.ActivatedAt,
		row.LastSeenAt,
		row.ExpiresAt,
		row.RevokedAt,
		row.Ip,
		row.UserAgent,
	)
	return &activated, nil
}

func (r *Repository) UpdateLastSeen(ctx context.Context, id uuid.UUID, now time.Time) error {
	if err := r.queries.UpdateSessionLastSeen(ctx, UpdateSessionLastSeenParams{
		LastSeenAt: now,
		ID:         id,
	}); err != nil {
		return fmt.Errorf("update session last seen: %w", err)
	}

	return nil
}

func (r *Repository) Revoke(ctx context.Context, id uuid.UUID, now time.Time) (*session.Session, error) {
	row, err := r.queries.RevokeSession(ctx, RevokeSessionParams{
		RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		ID:        id,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, session.ErrNotFound
		}

		return nil, fmt.Errorf("revoke session: %w", err)
	}

	revoked := toDomain(
		row.ID,
		row.UserID,
		row.CompanyID,
		row.TokenHash,
		row.CreatedAt,
		row.ActivatedAt,
		row.LastSeenAt,
		row.ExpiresAt,
		row.RevokedAt,
		row.Ip,
		row.UserAgent,
	)
	return &revoked, nil
}

func toDomain(
	id uuid.UUID,
	userID uuid.UUID,
	companyID uuid.UUID,
	tokenHash []byte,
	createdAt time.Time,
	activatedAt pgtype.Timestamptz,
	lastSeenAt time.Time,
	expiresAt time.Time,
	revokedAt pgtype.Timestamptz,
	ip *netip.Addr,
	userAgent pgtype.Text,
) session.Session {
	s := session.Session{
		ID:         id,
		UserID:     userID,
		CompanyID:  companyID,
		TokenHash:  tokenHash,
		CreatedAt:  createdAt,
		LastSeenAt: lastSeenAt,
		ExpiresAt:  expiresAt,
		UserAgent:  userAgent.String,
	}
	if activatedAt.Valid {
		t := activatedAt.Time
		s.ActivatedAt = &t
	}
	if revokedAt.Valid {
		t := revokedAt.Time
		s.RevokedAt = &t
	}
	if ip != nil {
		s.IP = *ip
	}

	return s
}

func optionalAddr(addr netip.Addr) *netip.Addr {
	if !addr.IsValid() {
		return nil
	}

	return &addr
}

func optionalText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}

	return pgtype.Text{String: value, Valid: true}
}
