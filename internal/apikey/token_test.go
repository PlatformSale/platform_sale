package apikey_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

func TestGenerateToken(t *testing.T) {
	t.Parallel()

	token, err := apikey.GenerateToken()
	require.NoError(t, err)

	assert.Len(t, token.KeyID, 16)
	assert.Equal(t, strings.ToLower(token.KeyID), token.KeyID)
	assert.NotEmpty(t, token.Secret)
	assert.Equal(t, "ps_live_"+token.KeyID+"_"+token.Secret, token.Value)
	assert.Equal(t, apikey.HashToken(token.Value), token.Hash)

	keyID, secret, ok := apikey.ParseToken(token.Value)
	require.True(t, ok)
	assert.Equal(t, token.KeyID, keyID)
	assert.Equal(t, token.Secret, secret)

	other, err := apikey.GenerateToken()
	require.NoError(t, err)
	assert.NotEqual(t, token.KeyID, other.KeyID)
	assert.NotEqual(t, token.Value, other.Value)
}

func TestParseTokenRejectsInvalidTokens(t *testing.T) {
	t.Parallel()

	valid, err := apikey.GenerateToken()
	require.NoError(t, err)
	validKeyID := valid.KeyID
	validSecret := valid.Secret

	cases := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "wrong prefix", token: "ps_test_" + validKeyID + "_" + validSecret},
		{name: "missing prefix", token: validKeyID + "_" + validSecret},
		{name: "missing separator", token: "ps_live_" + validKeyID + validSecret},
		{name: "extra separator", token: valid.Value + "_extra"},
		{name: "short key id", token: "ps_live_abc_" + validSecret},
		{name: "uppercase key id", token: "ps_live_" + strings.ToUpper(validKeyID) + "_" + validSecret},
		{name: "non-hex key id", token: "ps_live_zzzzzzzzzzzzzzzz_" + validSecret},
		{name: "short secret", token: "ps_live_" + validKeyID + "_short"},
		{name: "invalid secret alphabet", token: "ps_live_" + validKeyID + "_" + strings.Repeat("!", 43)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, _, ok := apikey.ParseToken(tc.token)
			assert.False(t, ok)
		})
	}
}

func TestVerifyTokenHash(t *testing.T) {
	t.Parallel()

	token := "ps_live_0123456789abcdef_secret"
	hash := apikey.HashToken(token)

	assert.True(t, apikey.VerifyTokenHash(hash, token))
	assert.False(t, apikey.VerifyTokenHash(hash, token+"x"))
	assert.False(t, apikey.VerifyTokenHash(hash, "other"))
	assert.False(t, apikey.VerifyTokenHash(nil, token))
	assert.Len(t, hash, 32)
}

func TestKeyPrefix(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "ps_live_0123456789abcdef", apikey.KeyPrefix("0123456789abcdef"))
	key := apikey.Key{KeyID: "0123456789abcdef"}
	assert.Equal(t, "ps_live_0123456789abcdef", key.KeyPrefix())
}
