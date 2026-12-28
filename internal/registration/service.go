package registration

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/user"
)

const (
	ConfirmTokenPurpose    = "email_confirm"
	DefaultConfirmTokenTTL = 24 * time.Hour
)

type CompanyRepository interface {
	Create(ctx context.Context, c company.Company) (*company.Company, error)
	GetByID(ctx context.Context, id uuid.UUID) (*company.Company, error)
	UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState company.State, updatedAt time.Time) (*company.Company, error)
}

type UserRepository interface {
	Create(ctx context.Context, u user.User) (*user.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*user.User, error)
	UpdateState(ctx context.Context, id uuid.UUID, currentState, nextState user.State, updatedAt time.Time) (*user.User, error)
}

type BusinessLineRepository interface {
	CreateBusinessLine(ctx context.Context, l company.BusinessLine) (*company.BusinessLine, error)
}

type AuditRecorder interface {
	Create(ctx context.Context, e *audit.Entry) (*audit.Entry, error)
}

type ConfirmationJob struct {
	CompanyID   uuid.UUID
	UserID      uuid.UUID
	To          string
	CompanyName string
	ConfirmURL  string
}

type JobEnqueuer interface {
	EnqueueConfirmation(ctx context.Context, job ConfirmationJob) error
}

type Repositories struct {
	Companies     CompanyRepository
	Users         UserRepository
	BusinessLines BusinessLineRepository
	Jobs          JobEnqueuer
	Audit         AuditRecorder
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(repos Repositories) error) error
}

type EmailSender interface {
	SendConfirmation(ctx context.Context, to, companyName, confirmURL string) error
}

type Config struct {
	BaseDomain   string
	BaseURL      string
	ConfirmTTL   time.Duration
	Now          func() time.Time
	Translations *i18n.Bundle
}

type Service struct {
	transactor   Transactor
	tokens       *securetoken.Codec
	translations *i18n.Bundle
	baseDomain   string
	baseURL      string
	now          func() time.Time
	confirmTTL   time.Duration
}

func NewService(transactor Transactor, tokens *securetoken.Codec, cfg Config) (*Service, error) {
	if transactor == nil {
		return nil, fmt.Errorf("%w: transactor is required", ErrInvalidConfig)
	}
	if tokens == nil {
		return nil, fmt.Errorf("%w: token codec is required", ErrInvalidConfig)
	}
	if cfg.Translations == nil {
		return nil, fmt.Errorf("%w: translations are required", ErrInvalidConfig)
	}

	baseDomain, err := hostname.Normalize(cfg.BaseDomain)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://" + baseDomain
	}

	confirmTTL := cfg.ConfirmTTL
	if confirmTTL == 0 {
		confirmTTL = DefaultConfirmTokenTTL
	}
	if confirmTTL < 0 {
		return nil, fmt.Errorf("%w: confirm ttl must not be negative", ErrInvalidConfig)
	}

	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		transactor:   transactor,
		tokens:       tokens,
		translations: cfg.Translations,
		baseDomain:   baseDomain,
		baseURL:      baseURL,
		now:          now,
		confirmTTL:   confirmTTL,
	}, nil
}

type RegisterInput struct {
	CompanyName string
	Subdomain   string
	Email       string
}

type RegisterResult struct {
	Company *company.Company
	User    *user.User
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (*RegisterResult, error) {
	now := s.now().UTC()

	subdomain, err := company.NormalizeSubdomain(input.Subdomain)
	if err != nil {
		return nil, err
	}
	domain := subdomain + "." + s.baseDomain

	c, err := company.New(input.CompanyName, domain, now)
	if err != nil {
		return nil, err
	}
	if _, err := user.NormalizeEmail(input.Email); err != nil {
		return nil, err
	}

	var (
		createdCompany *company.Company
		createdUser    *user.User
	)
	err = s.transactor.WithinTx(ctx, func(repos Repositories) error {
		if repos.Jobs == nil {
			return fmt.Errorf("%w: job enqueuer is required", ErrInvalidConfig)
		}
		if repos.BusinessLines == nil {
			return fmt.Errorf("%w: business line repository is required", ErrInvalidConfig)
		}
		if repos.Audit == nil {
			return fmt.Errorf("%w: audit recorder is required", ErrInvalidConfig)
		}

		created, createErr := repos.Companies.Create(ctx, *c)
		if createErr != nil {
			return createErr
		}

		u, userErr := user.New(created.ID, input.Email, now)
		if userErr != nil {
			return userErr
		}
		createdUserRecord, userErr := repos.Users.Create(ctx, *u)
		if userErr != nil {
			return userErr
		}

		defaultName := s.translations.DefaultLocalizer().T("business_line.default.main")
		line, lineErr := company.NewBusinessLine(created.ID, defaultName, now)
		if lineErr != nil {
			return lineErr
		}
		createdLine, lineErr := repos.BusinessLines.CreateBusinessLine(ctx, *line)
		if lineErr != nil {
			return lineErr
		}

		token, signErr := s.tokens.Sign(securetoken.Claims{
			Purpose:   ConfirmTokenPurpose,
			CompanyID: created.ID,
			UserID:    createdUserRecord.ID,
			ExpiresAt: now.Add(s.confirmTTL),
		})
		if signErr != nil {
			return fmt.Errorf("sign confirmation token: %w", signErr)
		}

		if enqueueErr := repos.Jobs.EnqueueConfirmation(ctx, ConfirmationJob{
			CompanyID:   created.ID,
			UserID:      createdUserRecord.ID,
			To:          createdUserRecord.Email,
			CompanyName: created.Name,
			ConfirmURL:  s.confirmURL(token),
		}); enqueueErr != nil {
			return fmt.Errorf("enqueue confirmation email: %w", enqueueErr)
		}

		actor := audit.UserActor(createdUserRecord.ID)

		companyEntry, entryErr := newCompanyCreatedEntry(created, actor, now)
		if entryErr != nil {
			return entryErr
		}
		if auditErr := recordAudit(ctx, repos.Audit, companyEntry); auditErr != nil {
			return auditErr
		}

		userEntry, entryErr := newUserCreatedEntry(createdUserRecord, actor, now)
		if entryErr != nil {
			return entryErr
		}
		if auditErr := recordAudit(ctx, repos.Audit, userEntry); auditErr != nil {
			return auditErr
		}

		lineEntry, entryErr := newBusinessLineCreatedEntry(createdLine, actor, now)
		if entryErr != nil {
			return entryErr
		}
		if auditErr := recordAudit(ctx, repos.Audit, lineEntry); auditErr != nil {
			return auditErr
		}

		createdCompany = created
		createdUser = createdUserRecord
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &RegisterResult{
		Company: createdCompany,
		User:    createdUser,
	}, nil
}

type ConfirmResult struct {
	Company          *company.Company
	User             *user.User
	AlreadyConfirmed bool
}

func (s *Service) InspectConfirmToken(token string) error {
	_, err := s.tokens.Verify(token, ConfirmTokenPurpose)
	return err
}

func (s *Service) Confirm(ctx context.Context, token string) (*ConfirmResult, error) {
	claims, err := s.tokens.Verify(token, ConfirmTokenPurpose)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	var result ConfirmResult

	err = s.transactor.WithinTx(ctx, func(repos Repositories) error {
		if repos.Audit == nil {
			return fmt.Errorf("%w: audit recorder is required", ErrInvalidConfig)
		}

		companyRecord, err := repos.Companies.GetByID(ctx, claims.CompanyID)
		if err != nil {
			if errors.Is(err, company.ErrNotFound) {
				return ErrInvalidToken
			}
			return err
		}

		userRecord, err := repos.Users.GetByID(ctx, claims.UserID)
		if err != nil {
			if errors.Is(err, user.ErrNotFound) {
				return ErrInvalidToken
			}
			return err
		}
		if userRecord.CompanyID != companyRecord.ID {
			return ErrInvalidToken
		}
		if companyRecord.State == company.StateInactive || userRecord.State == user.StateInactive {
			return ErrInvalidToken
		}

		companyActivated := false
		userActivated := false
		var (
			companyFrom, companyTo company.State
			userFrom, userTo       user.State
		)

		if companyRecord.State == company.StatePending {
			previousState := companyRecord.State
			if err := companyRecord.Transition(company.StateActive); err != nil {
				return err
			}
			updated, updateErr := repos.Companies.UpdateState(ctx, companyRecord.ID, previousState, companyRecord.State, now)
			if updateErr != nil {
				if !errors.Is(updateErr, company.ErrStateConflict) {
					return updateErr
				}
				refreshed, getErr := repos.Companies.GetByID(ctx, companyRecord.ID)
				if getErr != nil {
					return getErr
				}
				switch refreshed.State {
				case company.StateActive:
					companyRecord = refreshed
				case company.StateInactive:
					return ErrInvalidToken
				default:
					return updateErr
				}
			} else {
				companyRecord = updated
				companyActivated = true
				companyFrom = previousState
				companyTo = updated.State
			}
		}

		if userRecord.State == user.StatePending {
			previousState := userRecord.State
			if err := userRecord.Transition(user.StateActive); err != nil {
				return err
			}
			updated, updateErr := repos.Users.UpdateState(ctx, userRecord.ID, previousState, userRecord.State, now)
			if updateErr != nil {
				if !errors.Is(updateErr, user.ErrStateConflict) {
					return updateErr
				}
				refreshed, getErr := repos.Users.GetByID(ctx, userRecord.ID)
				if getErr != nil {
					return getErr
				}
				switch refreshed.State {
				case user.StateActive:
					userRecord = refreshed
				case user.StateInactive:
					return ErrInvalidToken
				default:
					return updateErr
				}
			} else {
				userRecord = updated
				userActivated = true
				userFrom = previousState
				userTo = updated.State
			}
		}

		actor := audit.UserActor(userRecord.ID)
		if companyActivated {
			entry, entryErr := newCompanyStateChangedEntry(companyRecord.ID, companyFrom, companyTo, actor, now)
			if entryErr != nil {
				return entryErr
			}
			if auditErr := recordAudit(ctx, repos.Audit, entry); auditErr != nil {
				return auditErr
			}
		}
		if userActivated {
			entry, entryErr := newUserStateChangedEntry(companyRecord.ID, userRecord.ID, userFrom, userTo, actor, now)
			if entryErr != nil {
				return entryErr
			}
			if auditErr := recordAudit(ctx, repos.Audit, entry); auditErr != nil {
				return auditErr
			}
		}

		result = ConfirmResult{
			Company:          companyRecord,
			User:             userRecord,
			AlreadyConfirmed: !companyActivated && !userActivated,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (s *Service) confirmURL(token string) string {
	return s.baseURL + "/join/confirm?token=" + url.QueryEscape(token)
}

func recordAudit(ctx context.Context, recorder AuditRecorder, entry *audit.Entry) error {
	if _, err := recorder.Create(ctx, entry); err != nil {
		return fmt.Errorf("record audit entry: %w", err)
	}

	return nil
}
