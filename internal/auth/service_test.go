package auth_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/auth"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/user"
)

type fakeUsers struct {
	byID    map[uuid.UUID]*user.User
	byEmail map[string]*user.User
	err     error
}

func (r *fakeUsers) GetByID(_ context.Context, id uuid.UUID) (*user.User, error) {
	if r.err != nil {
		return nil, r.err
	}

	u, ok := r.byID[id]
	if !ok {
		return nil, user.ErrNotFound
	}

	return u, nil
}

func (r *fakeUsers) GetByCompanyAndEmail(_ context.Context, _ uuid.UUID, email string) (*user.User, error) {
	if r.err != nil {
		return nil, r.err
	}

	u, ok := r.byEmail[email]
	if !ok {
		return nil, user.ErrNotFound
	}

	return u, nil
}

type fakeSessions struct {
	startResult     *session.StartLoginResult
	startErr        error
	startInput      session.StartLoginInput
	startCalls      int
	verifyResult    *session.VerifyLoginResult
	verifyErr       error
	verifyToken     string
	verifyCompanyID uuid.UUID
	verifyCalls     int
	revoked         []uuid.UUID
	revokeErr       error
	authenticate    *session.Session
	authenticateErr error
	authToken       string
	authCompanyID   uuid.UUID
}

func (s *fakeSessions) Authenticate(_ context.Context, token string, companyID uuid.UUID) (*session.Session, error) {
	s.authToken = token
	s.authCompanyID = companyID
	if s.authenticateErr != nil {
		return nil, s.authenticateErr
	}

	return s.authenticate, nil
}

func (s *fakeSessions) StartLogin(_ context.Context, input session.StartLoginInput) (*session.StartLoginResult, error) {
	s.startCalls++
	s.startInput = input
	if s.startErr != nil {
		return nil, s.startErr
	}

	return s.startResult, nil
}

func (s *fakeSessions) VerifyLogin(_ context.Context, linkToken string, companyID uuid.UUID) (*session.VerifyLoginResult, error) {
	s.verifyCalls++
	s.verifyToken = linkToken
	s.verifyCompanyID = companyID
	if s.verifyErr != nil {
		return nil, s.verifyErr
	}

	return s.verifyResult, nil
}

func (s *fakeSessions) Revoke(_ context.Context, sessionID uuid.UUID) error {
	s.revoked = append(s.revoked, sessionID)
	return s.revokeErr
}

type fakeSender struct {
	to       string
	loginURL string
	calls    int
	err      error
}

func (s *fakeSender) SendLoginLink(_ context.Context, to, loginURL string) error {
	s.calls++
	s.to = to
	s.loginURL = loginURL
	return s.err
}

func newTestService(t *testing.T, users auth.UserRepository, sessions auth.SessionService, sender auth.LinkSender, cfg auth.Config) *auth.Service {
	t.Helper()

	svc, err := auth.NewService(users, sessions, sender, cfg)
	require.NoError(t, err)

	return svc
}

func baseVerifyUsers(u *user.User) *fakeUsers {
	return &fakeUsers{byID: map[uuid.UUID]*user.User{u.ID: u}}
}

func TestNewService(t *testing.T) {
	t.Parallel()

	_, err := auth.NewService(nil, &fakeSessions{}, &fakeSender{}, auth.Config{})
	require.ErrorIs(t, err, auth.ErrInvalidConfig)
	_, err = auth.NewService(&fakeUsers{}, nil, &fakeSender{}, auth.Config{})
	require.ErrorIs(t, err, auth.ErrInvalidConfig)
	_, err = auth.NewService(&fakeUsers{}, &fakeSessions{}, nil, auth.Config{})
	require.ErrorIs(t, err, auth.ErrInvalidConfig)
	_, err = auth.NewService(&fakeUsers{}, &fakeSessions{}, &fakeSender{}, auth.Config{Scheme: "ftp"})
	require.ErrorIs(t, err, auth.ErrInvalidConfig)

	svc, err := auth.NewService(&fakeUsers{}, &fakeSessions{}, &fakeSender{}, auth.Config{})
	require.NoError(t, err)
	require.NotNil(t, svc)
}

func TestRequestLink(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	activeUser := &user.User{ID: uuid.New(), CompanyID: companyID, Email: "user@example.com", State: user.StateActive}
	sessionID := uuid.New()

	baseUsers := func() *fakeUsers {
		return &fakeUsers{
			byEmail: map[string]*user.User{activeUser.Email: activeUser},
			byID:    map[uuid.UUID]*user.User{activeUser.ID: activeUser},
		}
	}
	baseSessions := func() *fakeSessions {
		return &fakeSessions{
			startResult: &session.StartLoginResult{
				Session:   &session.Session{ID: sessionID, UserID: activeUser.ID},
				LinkToken: "link-token",
			},
		}
	}

	input := auth.RequestLinkInput{
		CompanyID:     companyID,
		CompanyDomain: "acme.main-domain.com",
		Email:         "  USER@Example.com ",
		IP:            netip.MustParseAddr("203.0.113.10"),
		UserAgent:     "agent",
	}

	t.Run("sends link to active user", func(t *testing.T) {
		t.Parallel()

		sessions := baseSessions()
		sender := &fakeSender{}
		svc := newTestService(t, baseUsers(), sessions, sender, auth.Config{})

		require.NoError(t, svc.RequestLink(context.Background(), input))

		require.Equal(t, 1, sessions.startCalls)
		assert.Equal(t, companyID, sessions.startInput.CompanyID)
		assert.Equal(t, activeUser.ID, sessions.startInput.UserID)
		assert.Equal(t, input.IP, sessions.startInput.IP)
		assert.Equal(t, "agent", sessions.startInput.UserAgent)

		require.Equal(t, 1, sender.calls)
		assert.Equal(t, activeUser.Email, sender.to)
		assert.Equal(t, "https://acme.main-domain.com/office/login#token=link-token", sender.loginURL)
	})

	t.Run("uses http scheme for local development", func(t *testing.T) {
		t.Parallel()

		sender := &fakeSender{}
		svc := newTestService(t, baseUsers(), baseSessions(), sender, auth.Config{Scheme: "http"})

		require.NoError(t, svc.RequestLink(context.Background(), input))
		assert.Equal(t, "http://acme.main-domain.com/office/login#token=link-token", sender.loginURL)
	})

	t.Run("unknown user is ignored", func(t *testing.T) {
		t.Parallel()

		sessions := baseSessions()
		sender := &fakeSender{}
		svc := newTestService(t, &fakeUsers{}, sessions, sender, auth.Config{})

		input := input
		input.Email = "missing@example.com"

		require.NoError(t, svc.RequestLink(context.Background(), input))
		assert.Equal(t, 0, sessions.startCalls)
		assert.Equal(t, 0, sender.calls)
	})

	t.Run("pending user is ignored", func(t *testing.T) {
		t.Parallel()

		pending := &user.User{ID: uuid.New(), CompanyID: companyID, Email: "pending@example.com", State: user.StatePending}
		users := &fakeUsers{byEmail: map[string]*user.User{pending.Email: pending}}
		sessions := baseSessions()
		sender := &fakeSender{}
		svc := newTestService(t, users, sessions, sender, auth.Config{})

		input := input
		input.Email = pending.Email

		require.NoError(t, svc.RequestLink(context.Background(), input))
		assert.Equal(t, 0, sessions.startCalls)
		assert.Equal(t, 0, sender.calls)
	})

	t.Run("invalid email", func(t *testing.T) {
		t.Parallel()

		svc := newTestService(t, baseUsers(), baseSessions(), &fakeSender{}, auth.Config{})
		input := input
		input.Email = "not-an-email"

		require.ErrorIs(t, svc.RequestLink(context.Background(), input), user.ErrInvalidEmail)
	})

	t.Run("repository error", func(t *testing.T) {
		t.Parallel()

		users := baseUsers()
		users.err = errors.New("db down")
		svc := newTestService(t, users, baseSessions(), &fakeSender{}, auth.Config{})

		require.Error(t, svc.RequestLink(context.Background(), input))
	})

	t.Run("start login error", func(t *testing.T) {
		t.Parallel()

		sessions := baseSessions()
		sessions.startErr = errors.New("db down")
		svc := newTestService(t, baseUsers(), sessions, &fakeSender{}, auth.Config{})

		require.Error(t, svc.RequestLink(context.Background(), input))
	})

	t.Run("sender error", func(t *testing.T) {
		t.Parallel()

		sender := &fakeSender{err: errors.New("smtp down")}
		svc := newTestService(t, baseUsers(), baseSessions(), sender, auth.Config{})

		require.Error(t, svc.RequestLink(context.Background(), input))
	})
}

func TestVerifyLink(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	activeUser := &user.User{ID: uuid.New(), CompanyID: companyID, Email: "user@example.com", State: user.StateActive}
	activatedSession := &session.Session{ID: uuid.New(), UserID: activeUser.ID, CompanyID: companyID}

	t.Run("activates session for active user", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"},
		}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: activeUser}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		result, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.NoError(t, err)
		assert.Equal(t, activatedSession, result.Session)
		assert.Equal(t, "session-token", result.SessionToken)
		assert.Equal(t, activeUser, result.User)
		assert.Equal(t, "link-token", sessions.verifyToken)
		assert.Equal(t, companyID, sessions.verifyCompanyID)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("invalid token", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{verifyErr: session.ErrInvalidLink}
		svc := newTestService(t, &fakeUsers{}, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "bad", companyID)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("missing company", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"}}
		svc := newTestService(t, baseVerifyUsers(activeUser), sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", uuid.Nil)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Equal(t, 0, sessions.verifyCalls)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("session from another company revokes activated session", func(t *testing.T) {
		t.Parallel()

		otherSession := &session.Session{ID: uuid.New(), UserID: activeUser.ID, CompanyID: uuid.New()}
		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: otherSession, SessionToken: "session-token"},
		}
		svc := newTestService(t, baseVerifyUsers(activeUser), sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Equal(t, []uuid.UUID{otherSession.ID}, sessions.revoked)
	})

	t.Run("user from another company revokes activated session", func(t *testing.T) {
		t.Parallel()

		otherUser := &user.User{ID: activeUser.ID, CompanyID: uuid.New(), Email: activeUser.Email, State: user.StateActive}
		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"},
		}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: otherUser}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Equal(t, []uuid.UUID{activatedSession.ID}, sessions.revoked)
	})

	t.Run("inactive user revokes activated session", func(t *testing.T) {
		t.Parallel()

		inactive := &user.User{ID: activeUser.ID, CompanyID: companyID, Email: activeUser.Email, State: user.StateInactive}
		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"},
		}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: inactive}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Equal(t, []uuid.UUID{activatedSession.ID}, sessions.revoked)
	})

	t.Run("deleted user revokes activated session", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"},
		}
		svc := newTestService(t, &fakeUsers{}, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidLink)
		assert.Equal(t, []uuid.UUID{activatedSession.ID}, sessions.revoked)
	})

	t.Run("user repository error", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{
			verifyResult: &session.VerifyLoginResult{Session: activatedSession, SessionToken: "session-token"},
		}
		users := &fakeUsers{err: errors.New("db down")}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.VerifyLink(context.Background(), "link-token", companyID)
		require.Error(t, err)
		assert.Empty(t, sessions.revoked)
	})
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	activeUser := &user.User{ID: uuid.New(), CompanyID: companyID, Email: "user@example.com", State: user.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: activeUser.ID, CompanyID: companyID}

	t.Run("active user", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{authenticate: current}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: activeUser}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		got, err := svc.Authenticate(context.Background(), "session-token", companyID)
		require.NoError(t, err)
		assert.Equal(t, current, got)
		assert.Equal(t, companyID, sessions.authCompanyID)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("invalid token", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{authenticateErr: session.ErrInvalidToken}
		svc := newTestService(t, &fakeUsers{}, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "bad", companyID)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("missing company", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{authenticate: current}
		svc := newTestService(t, baseVerifyUsers(activeUser), sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "session-token", uuid.Nil)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("session from another company is rejected", func(t *testing.T) {
		t.Parallel()

		otherCompanyID := uuid.New()
		otherSession := &session.Session{ID: current.ID, UserID: activeUser.ID, CompanyID: otherCompanyID}
		sessions := &fakeSessions{authenticate: otherSession}
		svc := newTestService(t, baseVerifyUsers(activeUser), sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "session-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Empty(t, sessions.revoked)
	})

	t.Run("user from another company revokes session", func(t *testing.T) {
		t.Parallel()

		otherUser := &user.User{ID: activeUser.ID, CompanyID: uuid.New(), Email: activeUser.Email, State: user.StateActive}
		sessions := &fakeSessions{authenticate: current}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: otherUser}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "session-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Equal(t, []uuid.UUID{current.ID}, sessions.revoked)
	})

	t.Run("inactive user revokes session", func(t *testing.T) {
		t.Parallel()

		inactive := &user.User{ID: activeUser.ID, CompanyID: companyID, Email: activeUser.Email, State: user.StateInactive}
		sessions := &fakeSessions{authenticate: current}
		users := &fakeUsers{byID: map[uuid.UUID]*user.User{activeUser.ID: inactive}}
		svc := newTestService(t, users, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "session-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Equal(t, []uuid.UUID{current.ID}, sessions.revoked)
	})

	t.Run("deleted user revokes session", func(t *testing.T) {
		t.Parallel()

		sessions := &fakeSessions{authenticate: current}
		svc := newTestService(t, &fakeUsers{}, sessions, &fakeSender{}, auth.Config{})

		_, err := svc.Authenticate(context.Background(), "session-token", companyID)
		require.ErrorIs(t, err, session.ErrInvalidToken)
		assert.Equal(t, []uuid.UUID{current.ID}, sessions.revoked)
	})
}
