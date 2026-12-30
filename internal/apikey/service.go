package apikey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
)

const (
	DefaultLastUsedThrottle = 5 * time.Minute
	maxTokenAttempts        = 3
)

type Repository interface {
	Create(ctx context.Context, k *Key) (*Key, error)
	GetByIDAndCompany(ctx context.Context, id, companyID uuid.UUID) (*Key, error)
	GetByKeyIDAndCompany(ctx context.Context, keyID string, companyID uuid.UUID) (*Key, error)
	ListByCompany(ctx context.Context, companyID uuid.UUID) ([]Key, error)
	Revoke(ctx context.Context, id, companyID uuid.UUID, now time.Time) (*Key, error)
	UpdateLastUsed(ctx context.Context, id uuid.UUID, now time.Time) error
}

type AuditRecorder interface {
	Create(ctx context.Context, e *audit.Entry) (*audit.Entry, error)
}

type Repositories struct {
	APIKeys Repository
	Audit   AuditRecorder
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(repos Repositories) error) error
}

type Config struct {
	LastUsedThrottle time.Duration
	Now              func() time.Time
}

type CreateInput struct {
	Name           string
	Scopes         []string
	ExpiresAt      *time.Time
	BusinessLineID *uuid.UUID
}

type CreateResult struct {
	Key    *Key
	Secret string
}

type Service struct {
	repository       Repository
	transactor       Transactor
	lastUsedThrottle time.Duration
	now              func() time.Time
}

func NewService(repository Repository, transactor Transactor, cfg Config) (*Service, error) {
	if repository == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidConfig)
	}
	if transactor == nil {
		return nil, fmt.Errorf("%w: transactor is required", ErrInvalidConfig)
	}

	throttle := cfg.LastUsedThrottle
	if throttle < 0 {
		return nil, fmt.Errorf("%w: last used throttle must not be negative", ErrInvalidConfig)
	}
	if throttle == 0 {
		throttle = DefaultLastUsedThrottle
	}

	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		repository:       repository,
		transactor:       transactor,
		lastUsedThrottle: throttle,
		now:              now,
	}, nil
}

func (s *Service) List(ctx context.Context, companyID uuid.UUID) ([]Key, error) {
	return s.repository.ListByCompany(ctx, companyID)
}

func (s *Service) Create(ctx context.Context, actor audit.Actor, companyID uuid.UUID, input CreateInput) (*CreateResult, error) {
	normalizedName, err := NormalizeName(input.Name)
	if err != nil {
		return nil, err
	}

	scopes, err := ValidateScopes(input.Scopes)
	if err != nil {
		return nil, err
	}

	userID, err := actorUserID(actor)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	var expiresAt *time.Time
	if input.ExpiresAt != nil {
		expiry := input.ExpiresAt.UTC()
		if !expiry.After(now) {
			return nil, fmt.Errorf("%w: must be in the future", ErrInvalidExpiry)
		}
		expiresAt = &expiry
	}

	var result *CreateResult

	err = s.transactor.WithinTx(ctx, func(repos Repositories) error {
		var created *Key
		var token Token

		for attempt := 0; attempt < maxTokenAttempts; attempt++ {
			token, err = GenerateToken()
			if err != nil {
				return err
			}

			created, err = repos.APIKeys.Create(ctx, &Key{
				CompanyID:       companyID,
				Name:            normalizedName,
				KeyID:           token.KeyID,
				SecretHash:      token.Hash,
				Scopes:          scopes,
				CreatedByUserID: userID,
				CreatedAt:       now,
				ExpiresAt:       expiresAt,
				BusinessLineID:  input.BusinessLineID,
			})
			if err == nil {
				break
			}
			if !errors.Is(err, ErrKeyIDTaken) {
				return err
			}
		}
		if created == nil {
			return ErrKeyIDTaken
		}

		entry, err := newAPIKeyAuditEntry(
			created,
			actor,
			audit.ActionAPIKeyCreated,
			map[string][2]any{
				"name":             [2]any{nil, created.Name},
				"scopes":           [2]any{nil, created.Scopes},
				"expires_at":       [2]any{nil, formatTimePtr(created.ExpiresAt)},
				"business_line_id": [2]any{nil, OptionalUUIDString(created.BusinessLineID)},
			},
			created.CreatedAt,
		)
		if err != nil {
			return err
		}
		if err := recordAPIKeyAudit(ctx, repos.Audit, entry); err != nil {
			return err
		}

		result = &CreateResult{Key: created, Secret: token.Value}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *Service) Revoke(ctx context.Context, actor audit.Actor, companyID, id uuid.UUID) (*Key, error) {
	if companyID == uuid.Nil || id == uuid.Nil {
		return nil, ErrNotFound
	}

	var result *Key

	err := s.transactor.WithinTx(ctx, func(repos Repositories) error {
		current, err := repos.APIKeys.GetByIDAndCompany(ctx, id, companyID)
		if err != nil {
			return err
		}
		if current.RevokedAt != nil {
			result = current
			return nil
		}

		now := s.now().UTC()
		revoked, err := repos.APIKeys.Revoke(ctx, id, companyID, now)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				current, getErr := repos.APIKeys.GetByIDAndCompany(ctx, id, companyID)
				if getErr != nil {
					return getErr
				}
				if current.RevokedAt != nil {
					result = current
					return nil
				}
			}

			return err
		}

		entry, err := newAPIKeyAuditEntry(
			revoked,
			actor,
			audit.ActionAPIKeyRevoked,
			map[string][2]any{
				"revoked_at": [2]any{nil, formatTimePtr(revoked.RevokedAt)},
			},
			now,
		)
		if err != nil {
			return err
		}
		if err := recordAPIKeyAudit(ctx, repos.Audit, entry); err != nil {
			return err
		}

		result = revoked
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *Service) Authenticate(ctx context.Context, companyID uuid.UUID, token string) (*Key, error) {
	if companyID == uuid.Nil || token == "" {
		return nil, ErrInvalidToken
	}

	keyID, _, ok := ParseToken(token)
	if !ok {
		return nil, ErrInvalidToken
	}

	key, err := s.repository.GetByKeyIDAndCompany(ctx, keyID, companyID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidToken
		}

		return nil, err
	}
	if key.CompanyID != companyID {
		return nil, ErrInvalidToken
	}
	if !VerifyTokenHash(key.SecretHash, token) {
		return nil, ErrInvalidToken
	}

	now := s.now().UTC()
	if !key.IsActive(now) {
		return nil, ErrInvalidToken
	}

	if key.LastUsedAt == nil || now.Sub(*key.LastUsedAt) >= s.lastUsedThrottle {
		if err := s.repository.UpdateLastUsed(ctx, key.ID, now); err != nil {
			slog.Warn("update api key last used", "api_key_id", key.ID, "error", err)
		} else {
			lastUsed := now
			key.LastUsedAt = &lastUsed
		}
	}

	return key, nil
}

func actorUserID(actor audit.Actor) (uuid.UUID, error) {
	if actor.Type != audit.ActorTypeUser {
		return uuid.Nil, fmt.Errorf("%w: user actor is required", ErrInvalidActor)
	}

	id, err := uuid.Parse(actor.ID)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: user id must be a valid uuid", ErrInvalidActor)
	}

	return id, nil
}

func newAPIKeyAuditEntry(
	key *Key,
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
		CompanyID:      key.CompanyID,
		Actor:          actor,
		RootEntityType: audit.EntityTypeAPIKey,
		RootEntityID:   key.ID,
		EntityType:     audit.EntityTypeAPIKey,
		EntityID:       key.ID,
		Action:         action,
		Changes:        audit.NormalizeChanges(raw),
		CreatedAt:      createdAt,
	}, nil
}

func recordAPIKeyAudit(ctx context.Context, recorder AuditRecorder, entry *audit.Entry) error {
	if entry == nil || recorder == nil {
		return nil
	}

	if _, err := recorder.Create(ctx, entry); err != nil {
		return fmt.Errorf("record audit entry: %w", err)
	}

	return nil
}

func formatTimePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}

	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func OptionalUUIDString(value *uuid.UUID) *string {
	if value == nil {
		return nil
	}

	formatted := value.String()
	return &formatted
}
