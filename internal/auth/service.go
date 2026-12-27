package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/user"
)

const (
	DefaultScheme = "https"
	LoginPath     = "/office/login"
)

type UserRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*user.User, error)
	GetByCompanyAndEmail(ctx context.Context, companyID uuid.UUID, email string) (*user.User, error)
}

type SessionService interface {
	StartLogin(ctx context.Context, input session.StartLoginInput) (*session.StartLoginResult, error)
	VerifyLogin(ctx context.Context, linkToken string, companyID uuid.UUID) (*session.VerifyLoginResult, error)
	Authenticate(ctx context.Context, token string, companyID uuid.UUID) (*session.Session, error)
	Revoke(ctx context.Context, sessionID uuid.UUID) error
}

type LinkSender interface {
	SendLoginLink(ctx context.Context, to, loginURL string) error
}

type Config struct {
	Scheme string
}

type Service struct {
	users    UserRepository
	sessions SessionService
	sender   LinkSender
	scheme   string
}

func NewService(users UserRepository, sessions SessionService, sender LinkSender, cfg Config) (*Service, error) {
	if users == nil {
		return nil, fmt.Errorf("%w: user repository is required", ErrInvalidConfig)
	}
	if sessions == nil {
		return nil, fmt.Errorf("%w: session service is required", ErrInvalidConfig)
	}
	if sender == nil {
		return nil, fmt.Errorf("%w: link sender is required", ErrInvalidConfig)
	}

	scheme := strings.ToLower(strings.TrimSpace(cfg.Scheme))
	if scheme == "" {
		scheme = DefaultScheme
	}
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: unsupported scheme %q", ErrInvalidConfig, cfg.Scheme)
	}

	return &Service{
		users:    users,
		sessions: sessions,
		sender:   sender,
		scheme:   scheme,
	}, nil
}

type RequestLinkInput struct {
	CompanyID     uuid.UUID
	CompanyDomain string
	Email         string
	IP            netip.Addr
	UserAgent     string
}

// RequestLink always succeeds silently for unknown or inactive users to avoid
// account enumeration.
func (s *Service) RequestLink(ctx context.Context, input RequestLinkInput) error {
	email, err := user.NormalizeEmail(input.Email)
	if err != nil {
		return err
	}

	u, err := s.users.GetByCompanyAndEmail(ctx, input.CompanyID, email)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil
		}

		return err
	}
	if u.State != user.StateActive {
		return nil
	}

	started, err := s.sessions.StartLogin(ctx, session.StartLoginInput{
		CompanyID: input.CompanyID,
		UserID:    u.ID,
		IP:        input.IP,
		UserAgent: input.UserAgent,
	})
	if err != nil {
		return err
	}

	if err := s.sender.SendLoginLink(ctx, u.Email, s.loginURL(input.CompanyDomain, started.LinkToken)); err != nil {
		return fmt.Errorf("send login link: %w", err)
	}

	return nil
}

type VerifyLinkResult struct {
	Session      *session.Session
	SessionToken string
	User         *user.User
}

func (s *Service) VerifyLink(ctx context.Context, linkToken string, companyID uuid.UUID) (*VerifyLinkResult, error) {
	if companyID == uuid.Nil {
		return nil, session.ErrInvalidLink
	}

	verified, err := s.sessions.VerifyLogin(ctx, linkToken, companyID)
	if err != nil {
		return nil, err
	}

	if verified.Session.CompanyID != companyID {
		s.revokeActivated(ctx, verified.Session.ID)
		return nil, session.ErrInvalidLink
	}

	u, err := s.users.GetByID(ctx, verified.Session.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			s.revokeActivated(ctx, verified.Session.ID)
			return nil, session.ErrInvalidLink
		}

		return nil, err
	}
	if u.CompanyID != companyID {
		s.revokeActivated(ctx, verified.Session.ID)
		return nil, session.ErrInvalidLink
	}
	if u.State != user.StateActive {
		s.revokeActivated(ctx, verified.Session.ID)
		return nil, session.ErrInvalidLink
	}

	return &VerifyLinkResult{
		Session:      verified.Session,
		SessionToken: verified.SessionToken,
		User:         u,
	}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string, companyID uuid.UUID) (*session.Session, error) {
	if companyID == uuid.Nil {
		return nil, session.ErrInvalidToken
	}

	current, err := s.sessions.Authenticate(ctx, token, companyID)
	if err != nil {
		return nil, err
	}

	if current.CompanyID != companyID {
		return nil, session.ErrInvalidToken
	}

	u, err := s.users.GetByID(ctx, current.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			s.revokeActivated(ctx, current.ID)
			return nil, session.ErrInvalidToken
		}

		return nil, err
	}
	if u.CompanyID != companyID {
		s.revokeActivated(ctx, current.ID)
		return nil, session.ErrInvalidToken
	}
	if u.State != user.StateActive {
		s.revokeActivated(ctx, current.ID)
		return nil, session.ErrInvalidToken
	}

	return current, nil
}

func (s *Service) revokeActivated(ctx context.Context, sessionID uuid.UUID) {
	if err := s.sessions.Revoke(ctx, sessionID); err != nil && !errors.Is(err, session.ErrNotFound) {
		slog.Warn("revoke session after failed login verification", "session_id", sessionID, "error", err)
	}
}

func (s *Service) loginURL(domain, token string) string {
	u := url.URL{
		Scheme:   s.scheme,
		Host:     domain,
		Path:     LoginPath,
		Fragment: "token=" + token,
	}

	return u.String()
}
