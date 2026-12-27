package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultLinkTTL          = 15 * time.Minute
	DefaultSessionTTL       = 12 * time.Hour
	DefaultLastSeenThrottle = 5 * time.Minute
)

type Repository interface {
	CreatePending(ctx context.Context, s Session) (*Session, error)
	GetByTokenHash(ctx context.Context, companyID uuid.UUID, tokenHash []byte) (*Session, error)
	Activate(ctx context.Context, companyID uuid.UUID, linkTokenHash, newTokenHash []byte, now time.Time, expiresAt time.Time) (*Session, error)
	UpdateLastSeen(ctx context.Context, id uuid.UUID, now time.Time) error
	Revoke(ctx context.Context, id uuid.UUID, now time.Time) (*Session, error)
}

type Config struct {
	LinkTTL          time.Duration
	SessionTTL       time.Duration
	LastSeenThrottle time.Duration
	Now              func() time.Time
}

type Service struct {
	repository       Repository
	linkTTL          time.Duration
	sessionTTL       time.Duration
	lastSeenThrottle time.Duration
	now              func() time.Time
}

func NewService(repository Repository, cfg Config) (*Service, error) {
	if repository == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidConfig)
	}

	linkTTL, err := positiveOrDefault("link ttl", cfg.LinkTTL, DefaultLinkTTL)
	if err != nil {
		return nil, err
	}
	sessionTTL, err := positiveOrDefault("session ttl", cfg.SessionTTL, DefaultSessionTTL)
	if err != nil {
		return nil, err
	}
	lastSeenThrottle, err := positiveOrDefault("last seen throttle", cfg.LastSeenThrottle, DefaultLastSeenThrottle)
	if err != nil {
		return nil, err
	}

	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		repository:       repository,
		linkTTL:          linkTTL,
		sessionTTL:       sessionTTL,
		lastSeenThrottle: lastSeenThrottle,
		now:              now,
	}, nil
}

func positiveOrDefault(name string, value, defaultValue time.Duration) (time.Duration, error) {
	if value < 0 {
		return 0, fmt.Errorf("%w: %s must not be negative", ErrInvalidConfig, name)
	}
	if value == 0 {
		return defaultValue, nil
	}

	return value, nil
}

type StartLoginInput struct {
	CompanyID uuid.UUID
	UserID    uuid.UUID
	IP        netip.Addr
	UserAgent string
}

type StartLoginResult struct {
	Session   *Session
	LinkToken string
}

func (s *Service) StartLogin(ctx context.Context, input StartLoginInput) (*StartLoginResult, error) {
	linkToken, linkTokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}

	pending, err := NewPending(input.CompanyID, input.UserID, linkTokenHash, s.now(), s.linkTTL, input.IP, input.UserAgent)
	if err != nil {
		return nil, err
	}

	created, err := s.repository.CreatePending(ctx, *pending)
	if err != nil {
		return nil, err
	}

	return &StartLoginResult{
		Session:   created,
		LinkToken: linkToken,
	}, nil
}

type VerifyLoginResult struct {
	Session      *Session
	SessionToken string
}

func (s *Service) VerifyLogin(ctx context.Context, linkToken string, companyID uuid.UUID) (*VerifyLoginResult, error) {
	if linkToken == "" || companyID == uuid.Nil {
		return nil, ErrInvalidLink
	}

	sessionToken, sessionTokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	activated, err := s.repository.Activate(
		ctx,
		companyID,
		HashToken(linkToken),
		sessionTokenHash,
		now,
		now.Add(s.sessionTTL),
	)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidLink
		}

		return nil, err
	}

	return &VerifyLoginResult{
		Session:      activated,
		SessionToken: sessionToken,
	}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string, companyID uuid.UUID) (*Session, error) {
	if token == "" || companyID == uuid.Nil {
		return nil, ErrInvalidToken
	}

	session, err := s.repository.GetByTokenHash(ctx, companyID, HashToken(token))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidToken
		}

		return nil, err
	}

	now := s.now().UTC()
	if !session.IsActive(now) {
		return nil, ErrInvalidToken
	}

	if now.Sub(session.LastSeenAt) >= s.lastSeenThrottle {
		if err := s.repository.UpdateLastSeen(ctx, session.ID, now); err != nil {
			slog.Warn("update session last seen", "session_id", session.ID, "error", err)
		} else {
			session.LastSeenAt = now
		}
	}

	return session, nil
}

func (s *Service) Revoke(ctx context.Context, sessionID uuid.UUID) error {
	if sessionID == uuid.Nil {
		return ErrNotFound
	}

	_, err := s.repository.Revoke(ctx, sessionID, s.now().UTC())
	return err
}

func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := s.Revoke(ctx, sessionID); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}

	return nil
}
