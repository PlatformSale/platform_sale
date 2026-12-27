package session_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/session"
)

var serviceNow = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

type fakeRepository struct {
	sessions            map[uuid.UUID]*session.Session
	byTokenHash         map[string]uuid.UUID
	updateLastSeenCalls int
	updateLastSeenErr   error
	revokeErr           error
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		sessions:    make(map[uuid.UUID]*session.Session),
		byTokenHash: make(map[string]uuid.UUID),
	}
}

func (r *fakeRepository) CreatePending(_ context.Context, s session.Session) (*session.Session, error) {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	stored := cloneSession(s)
	r.sessions[stored.ID] = &stored
	r.byTokenHash[string(stored.TokenHash)] = stored.ID

	result := cloneSession(stored)
	return &result, nil
}

func (r *fakeRepository) GetByTokenHash(_ context.Context, tokenHash []byte) (*session.Session, error) {
	id, ok := r.byTokenHash[string(tokenHash)]
	if !ok {
		return nil, session.ErrNotFound
	}

	result := cloneSession(*r.sessions[id])
	return &result, nil
}

func (r *fakeRepository) Activate(_ context.Context, linkTokenHash, newTokenHash []byte, now time.Time, expiresAt time.Time) (*session.Session, error) {
	id, ok := r.byTokenHash[string(linkTokenHash)]
	if !ok {
		return nil, session.ErrNotFound
	}

	s := r.sessions[id]
	if s.ActivatedAt != nil || s.RevokedAt != nil || !now.Before(s.ExpiresAt) {
		return nil, session.ErrNotFound
	}

	delete(r.byTokenHash, string(s.TokenHash))
	s.TokenHash = append([]byte(nil), newTokenHash...)
	s.ActivatedAt = &now
	s.LastSeenAt = now
	s.ExpiresAt = expiresAt
	r.byTokenHash[string(s.TokenHash)] = s.ID

	result := cloneSession(*s)
	return &result, nil
}

func (r *fakeRepository) UpdateLastSeen(_ context.Context, id uuid.UUID, now time.Time) error {
	r.updateLastSeenCalls++
	if r.updateLastSeenErr != nil {
		return r.updateLastSeenErr
	}

	s, ok := r.sessions[id]
	if !ok {
		return session.ErrNotFound
	}
	s.LastSeenAt = now

	return nil
}

func (r *fakeRepository) Revoke(_ context.Context, id uuid.UUID, now time.Time) (*session.Session, error) {
	if r.revokeErr != nil {
		return nil, r.revokeErr
	}

	s, ok := r.sessions[id]
	if !ok || s.RevokedAt != nil {
		return nil, session.ErrNotFound
	}
	s.RevokedAt = &now

	result := cloneSession(*s)
	return &result, nil
}

func cloneSession(s session.Session) session.Session {
	clone := s
	clone.TokenHash = append([]byte(nil), s.TokenHash...)
	if s.ActivatedAt != nil {
		t := *s.ActivatedAt
		clone.ActivatedAt = &t
	}
	if s.RevokedAt != nil {
		t := *s.RevokedAt
		clone.RevokedAt = &t
	}

	return clone
}

func newTestService(t *testing.T, repo session.Repository, now time.Time) *session.Service {
	t.Helper()

	svc, err := session.NewService(repo, session.Config{Now: func() time.Time { return now }})
	require.NoError(t, err)

	return svc
}

func TestNewService(t *testing.T) {
	t.Parallel()

	_, err := session.NewService(nil, session.Config{})
	require.ErrorIs(t, err, session.ErrInvalidConfig)

	repo := newFakeRepository()

	_, err = session.NewService(repo, session.Config{LinkTTL: -time.Second})
	require.ErrorIs(t, err, session.ErrInvalidConfig)
	_, err = session.NewService(repo, session.Config{SessionTTL: -time.Second})
	require.ErrorIs(t, err, session.ErrInvalidConfig)
	_, err = session.NewService(repo, session.Config{LastSeenThrottle: -time.Second})
	require.ErrorIs(t, err, session.ErrInvalidConfig)

	svc, err := session.NewService(repo, session.Config{})
	require.NoError(t, err)
	require.NotNil(t, svc)
}

func TestStartLogin(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	svc := newTestService(t, repo, serviceNow)
	userID := uuid.New()

	result, err := svc.StartLogin(context.Background(), session.StartLoginInput{
		UserID:    userID,
		IP:        netip.MustParseAddr("203.0.113.10"),
		UserAgent: "agent",
	})
	require.NoError(t, err)

	assert.NotEmpty(t, result.LinkToken)
	assert.Equal(t, userID, result.Session.UserID)
	assert.Equal(t, session.HashToken(result.LinkToken), result.Session.TokenHash)
	assert.Nil(t, result.Session.ActivatedAt)
	assert.True(t, result.Session.CreatedAt.Equal(serviceNow))
	assert.True(t, result.Session.ExpiresAt.Equal(serviceNow.Add(session.DefaultLinkTTL)))
	assert.Equal(t, "203.0.113.10", result.Session.IP.String())
	assert.Equal(t, "agent", result.Session.UserAgent)
}

func TestStartLoginRejectsInvalidUser(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, newFakeRepository(), serviceNow)

	_, err := svc.StartLogin(context.Background(), session.StartLoginInput{})
	require.ErrorIs(t, err, session.ErrInvalidUserID)
}

func TestVerifyLogin(t *testing.T) {
	t.Parallel()

	now := serviceNow
	repo := newFakeRepository()
	svc := newTestService(t, repo, now)
	userID := uuid.New()

	started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: userID})
	require.NoError(t, err)

	activatedAt := now.Add(5 * time.Minute)
	svc = newTestService(t, repo, activatedAt)

	result, err := svc.VerifyLogin(context.Background(), started.LinkToken)
	require.NoError(t, err)

	assert.NotEmpty(t, result.SessionToken)
	assert.NotEqual(t, started.LinkToken, result.SessionToken)
	assert.Equal(t, userID, result.Session.UserID)
	assert.Equal(t, session.HashToken(result.SessionToken), result.Session.TokenHash)
	assert.Equal(t, started.Session.ID, result.Session.ID)
	require.NotNil(t, result.Session.ActivatedAt)
	assert.True(t, result.Session.ActivatedAt.Equal(activatedAt))
	assert.True(t, result.Session.ExpiresAt.Equal(activatedAt.Add(session.DefaultSessionTTL)))

	t.Run("link token is single use", func(t *testing.T) {
		t.Parallel()

		_, err := svc.VerifyLogin(context.Background(), started.LinkToken)
		require.ErrorIs(t, err, session.ErrInvalidLink)
	})

	t.Run("session token no longer works after activation", func(t *testing.T) {
		t.Parallel()

		_, err := svc.Authenticate(context.Background(), started.LinkToken)
		require.ErrorIs(t, err, session.ErrInvalidToken)
	})

	t.Run("session token is active", func(t *testing.T) {
		t.Parallel()

		got, err := svc.Authenticate(context.Background(), result.SessionToken)
		require.NoError(t, err)
		assert.Equal(t, result.Session.ID, got.ID)
	})
}

func TestVerifyLoginRejectsInvalidLink(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	svc := newTestService(t, repo, serviceNow)

	_, err := svc.VerifyLogin(context.Background(), "")
	require.ErrorIs(t, err, session.ErrInvalidLink)

	_, err = svc.VerifyLogin(context.Background(), "unknown")
	require.ErrorIs(t, err, session.ErrInvalidLink)
}

func TestVerifyLoginRejectsExpiredLink(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	svc := newTestService(t, repo, serviceNow)
	started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: uuid.New()})
	require.NoError(t, err)

	svc = newTestService(t, repo, serviceNow.Add(session.DefaultLinkTTL))
	_, err = svc.VerifyLogin(context.Background(), started.LinkToken)
	require.ErrorIs(t, err, session.ErrInvalidLink)
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	svc := newTestService(t, repo, serviceNow)
	started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: uuid.New()})
	require.NoError(t, err)
	verified, err := svc.VerifyLogin(context.Background(), started.LinkToken)
	require.NoError(t, err)

	t.Run("unknown token", func(t *testing.T) {
		t.Parallel()

		_, err := svc.Authenticate(context.Background(), "unknown")
		require.ErrorIs(t, err, session.ErrInvalidToken)
		_, err = svc.Authenticate(context.Background(), "")
		require.ErrorIs(t, err, session.ErrInvalidToken)
	})

	t.Run("pending session token", func(t *testing.T) {
		t.Parallel()

		_, err := svc.Authenticate(context.Background(), started.LinkToken)
		require.ErrorIs(t, err, session.ErrInvalidToken)
	})

	t.Run("revoked session", func(t *testing.T) {
		t.Parallel()

		repo := newFakeRepository()
		svc := newTestService(t, repo, serviceNow)
		started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: uuid.New()})
		require.NoError(t, err)
		verified, err := svc.VerifyLogin(context.Background(), started.LinkToken)
		require.NoError(t, err)
		require.NoError(t, svc.Logout(context.Background(), verified.Session.ID))

		_, err = svc.Authenticate(context.Background(), verified.SessionToken)
		require.ErrorIs(t, err, session.ErrInvalidToken)
	})

	t.Run("expired session", func(t *testing.T) {
		t.Parallel()

		expired := newTestService(t, repo, serviceNow.Add(session.DefaultSessionTTL))
		_, err := expired.Authenticate(context.Background(), verified.SessionToken)
		require.ErrorIs(t, err, session.ErrInvalidToken)
	})

	t.Run("touches last seen with throttle", func(t *testing.T) {
		t.Parallel()

		repo := newFakeRepository()
		svc := newTestService(t, repo, serviceNow)
		started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: uuid.New()})
		require.NoError(t, err)
		verified, err := svc.VerifyLogin(context.Background(), started.LinkToken)
		require.NoError(t, err)

		_, err = svc.Authenticate(context.Background(), verified.SessionToken)
		require.NoError(t, err)
		assert.Equal(t, 0, repo.updateLastSeenCalls)

		svc = newTestService(t, repo, serviceNow.Add(session.DefaultLastSeenThrottle))
		got, err := svc.Authenticate(context.Background(), verified.SessionToken)
		require.NoError(t, err)
		assert.Equal(t, 1, repo.updateLastSeenCalls)
		assert.True(t, got.LastSeenAt.Equal(serviceNow.Add(session.DefaultLastSeenThrottle)))

		repo.updateLastSeenErr = errors.New("db down")
		svc = newTestService(t, repo, serviceNow.Add(2*session.DefaultLastSeenThrottle))
		got, err = svc.Authenticate(context.Background(), verified.SessionToken)
		require.NoError(t, err)
		assert.Equal(t, 2, repo.updateLastSeenCalls)
		assert.True(t, got.LastSeenAt.Equal(serviceNow.Add(session.DefaultLastSeenThrottle)))
	})
}

func TestLogout(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	svc := newTestService(t, repo, serviceNow)
	started, err := svc.StartLogin(context.Background(), session.StartLoginInput{UserID: uuid.New()})
	require.NoError(t, err)
	verified, err := svc.VerifyLogin(context.Background(), started.LinkToken)
	require.NoError(t, err)

	require.NoError(t, svc.Logout(context.Background(), verified.Session.ID))
	require.NoError(t, svc.Logout(context.Background(), verified.Session.ID))
	require.NoError(t, svc.Logout(context.Background(), uuid.New()))

	_, err = svc.Authenticate(context.Background(), verified.SessionToken)
	require.ErrorIs(t, err, session.ErrInvalidToken)

	require.ErrorIs(t, svc.Revoke(context.Background(), uuid.Nil), session.ErrNotFound)
	require.ErrorIs(t, svc.Revoke(context.Background(), uuid.New()), session.ErrNotFound)

	repo.revokeErr = errors.New("db down")
	require.Error(t, svc.Logout(context.Background(), verified.Session.ID))
}
