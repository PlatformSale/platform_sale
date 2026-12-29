package apikey_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

func TestNormalizeName(t *testing.T) {
	t.Parallel()

	normalized, err := apikey.NormalizeName("  CI key  ")
	require.NoError(t, err)
	assert.Equal(t, "CI key", normalized)

	_, err = apikey.NormalizeName("   ")
	require.ErrorIs(t, err, apikey.ErrInvalidName)

	_, err = apikey.NormalizeName(strings.Repeat("a", 101))
	require.ErrorIs(t, err, apikey.ErrInvalidName)

	_, err = apikey.NormalizeName("bad\nname")
	require.ErrorIs(t, err, apikey.ErrInvalidName)
}

func TestKeyState(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-time.Minute)
	future := now.Add(time.Minute)
	revokedAt := now.Add(-time.Minute)

	key := apikey.Key{}
	assert.Equal(t, apikey.StateActive, key.State(now))
	assert.True(t, key.IsActive(now))

	key.ExpiresAt = &future
	assert.Equal(t, apikey.StateActive, key.State(now))

	key.ExpiresAt = &expiredAt
	assert.Equal(t, apikey.StateExpired, key.State(now))
	assert.False(t, key.IsActive(now))

	key.RevokedAt = &revokedAt
	assert.Equal(t, apikey.StateRevoked, key.State(now))
	assert.False(t, key.IsActive(now))
}

func TestKeyHasScope(t *testing.T) {
	t.Parallel()

	key := apikey.Key{ID: uuid.New(), Scopes: []string{apikey.ScopeCustomersRead}}
	assert.True(t, key.HasScope(apikey.ScopeCustomersRead))
	assert.False(t, key.HasScope(apikey.ScopeCustomersWrite))
}
