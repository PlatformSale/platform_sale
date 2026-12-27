package session_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/session"
)

var (
	testNow = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	testIP  = netip.MustParseAddr("203.0.113.10")
)

func TestNewPending(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	userID := uuid.New()
	hash := session.HashToken("link-token")
	localNow := testNow.In(time.FixedZone("UTC+3", 3*60*60))

	s, err := session.NewPending(companyID, userID, hash, localNow, 15*time.Minute, testIP, "test-agent")
	require.NoError(t, err)

	assert.Equal(t, uuid.Nil, s.ID)
	assert.Equal(t, userID, s.UserID)
	assert.Equal(t, companyID, s.CompanyID)
	assert.Equal(t, hash, s.TokenHash)
	assert.True(t, s.CreatedAt.Equal(testNow))
	assert.Nil(t, s.ActivatedAt)
	assert.True(t, s.LastSeenAt.Equal(testNow))
	assert.True(t, s.ExpiresAt.Equal(testNow.Add(15*time.Minute)))
	assert.Nil(t, s.RevokedAt)
	assert.Equal(t, testIP, s.IP)
	assert.Equal(t, "test-agent", s.UserAgent)
	assert.True(t, s.IsPending(testNow))
	assert.False(t, s.IsActive(testNow))
}

func TestNewPendingRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	hash := session.HashToken("link-token")

	cases := []struct {
		name      string
		companyID uuid.UUID
		userID    uuid.UUID
		hash      []byte
		ttl       time.Duration
		wantErr   error
	}{
		{name: "empty company id", companyID: uuid.Nil, userID: uuid.New(), hash: hash, ttl: time.Minute, wantErr: session.ErrInvalidCompanyID},
		{name: "empty user id", companyID: uuid.New(), userID: uuid.Nil, hash: hash, ttl: time.Minute, wantErr: session.ErrInvalidUserID},
		{name: "short hash", companyID: uuid.New(), userID: uuid.New(), hash: []byte("short"), ttl: time.Minute, wantErr: session.ErrInvalidTokenHash},
		{name: "zero ttl", companyID: uuid.New(), userID: uuid.New(), hash: hash, ttl: 0, wantErr: session.ErrInvalidTTL},
		{name: "negative ttl", companyID: uuid.New(), userID: uuid.New(), hash: hash, ttl: -time.Second, wantErr: session.ErrInvalidTTL},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := session.NewPending(tc.companyID, tc.userID, tc.hash, testNow, tc.ttl, netip.Addr{}, "")
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestActivate(t *testing.T) {
	t.Parallel()

	s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, testIP, "agent")
	require.NoError(t, err)

	newHash := session.HashToken("session-token")
	activatedAt := testNow.Add(5 * time.Minute)
	require.NoError(t, s.Activate(newHash, activatedAt, 12*time.Hour))

	assert.Equal(t, newHash, s.TokenHash)
	require.NotNil(t, s.ActivatedAt)
	assert.True(t, s.ActivatedAt.Equal(activatedAt))
	assert.True(t, s.LastSeenAt.Equal(activatedAt))
	assert.True(t, s.ExpiresAt.Equal(activatedAt.Add(12*time.Hour)))
	assert.True(t, s.IsActive(activatedAt))
	assert.False(t, s.IsPending(activatedAt))
	assert.False(t, s.IsActive(activatedAt.Add(12*time.Hour)))
}

func TestActivateRejectsInvalidState(t *testing.T) {
	t.Parallel()

	t.Run("link expired", func(t *testing.T) {
		t.Parallel()

		s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, netip.Addr{}, "")
		require.NoError(t, err)

		err = s.Activate(session.HashToken("session-token"), testNow.Add(15*time.Minute), time.Hour)
		require.ErrorIs(t, err, session.ErrExpired)
	})

	t.Run("already activated", func(t *testing.T) {
		t.Parallel()

		s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, netip.Addr{}, "")
		require.NoError(t, err)
		require.NoError(t, s.Activate(session.HashToken("session-token"), testNow, time.Hour))

		err = s.Activate(session.HashToken("session-token"), testNow, time.Hour)
		require.ErrorIs(t, err, session.ErrNotPending)
	})

	t.Run("revoked", func(t *testing.T) {
		t.Parallel()

		s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, netip.Addr{}, "")
		require.NoError(t, err)
		s.Revoke(testNow)

		err = s.Activate(session.HashToken("session-token"), testNow, time.Hour)
		require.ErrorIs(t, err, session.ErrRevoked)
	})

	t.Run("invalid hash and ttl", func(t *testing.T) {
		t.Parallel()

		s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, netip.Addr{}, "")
		require.NoError(t, err)

		require.ErrorIs(t, s.Activate([]byte("short"), testNow, time.Hour), session.ErrInvalidTokenHash)
		require.ErrorIs(t, s.Activate(session.HashToken("session-token"), testNow, 0), session.ErrInvalidTTL)
	})
}

func TestRevokeAndTouch(t *testing.T) {
	t.Parallel()

	s, err := session.NewPending(uuid.New(), uuid.New(), session.HashToken("link-token"), testNow, 15*time.Minute, netip.Addr{}, "")
	require.NoError(t, err)
	require.NoError(t, s.Activate(session.HashToken("session-token"), testNow, time.Hour))

	s.Touch(testNow.Add(time.Minute))
	assert.True(t, s.LastSeenAt.Equal(testNow.Add(time.Minute)))

	s.Touch(testNow)
	assert.True(t, s.LastSeenAt.Equal(testNow.Add(time.Minute)))

	s.Revoke(testNow.Add(2 * time.Minute))
	require.NotNil(t, s.RevokedAt)
	assert.False(t, s.IsActive(testNow.Add(2*time.Minute)))

	s.Revoke(testNow.Add(time.Hour))
	assert.True(t, s.RevokedAt.Equal(testNow.Add(2*time.Minute)))
}
