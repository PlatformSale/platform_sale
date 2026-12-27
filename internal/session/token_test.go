package session_test

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/session"
)

func TestGenerateToken(t *testing.T) {
	t.Parallel()

	first, firstHash, err := session.GenerateToken()
	require.NoError(t, err)
	second, secondHash, err := session.GenerateToken()
	require.NoError(t, err)

	decoded, err := base64.RawURLEncoding.DecodeString(first)
	require.NoError(t, err)
	assert.Len(t, decoded, session.TokenBytes)
	assert.NotEqual(t, first, second)
	assert.NotEqual(t, firstHash, secondHash)
	assert.Equal(t, session.HashToken(first), firstHash)
	assert.Len(t, firstHash, 32)
}

func TestHashToken(t *testing.T) {
	t.Parallel()

	assert.Equal(t, session.HashToken("token"), session.HashToken("token"))
	assert.NotEqual(t, session.HashToken("token"), session.HashToken("other"))
	assert.Len(t, session.HashToken("token"), 32)
}
