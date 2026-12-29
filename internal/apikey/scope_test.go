package apikey_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

func TestAvailableScopes(t *testing.T) {
	t.Parallel()

	scopes := apikey.AvailableScopes()
	assert.Equal(t, []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}, scopes)

	scopes[0] = "mutated"
	assert.Equal(t, apikey.ScopeCustomersRead, apikey.AvailableScopes()[0])
	assert.True(t, apikey.IsKnownScope(apikey.ScopeCustomersRead))
	assert.True(t, apikey.IsKnownScope(apikey.ScopeCustomersWrite))
	assert.False(t, apikey.IsKnownScope("customers:delete"))
}

func TestNormalizeScopes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}, apikey.NormalizeScopes([]string{
		" customers:write ",
		"customers:read",
		"customers:read",
		"",
		"  ",
	}))
	assert.Empty(t, apikey.NormalizeScopes(nil))
}

func TestValidateScopes(t *testing.T) {
	t.Parallel()

	normalized, err := apikey.ValidateScopes([]string{"customers:write", "customers:read", "customers:write"})
	require.NoError(t, err)
	assert.Equal(t, []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}, normalized)

	_, err = apikey.ValidateScopes(nil)
	require.ErrorIs(t, err, apikey.ErrInvalidScopes)

	_, err = apikey.ValidateScopes([]string{"   "})
	require.ErrorIs(t, err, apikey.ErrInvalidScopes)

	_, err = apikey.ValidateScopes([]string{"customers:delete"})
	require.ErrorIs(t, err, apikey.ErrInvalidScopes)
}
