package securetoken_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
)

var (
	testKey         = []byte("0123456789abcdef0123456789abcdef")
	testPreviousKey = []byte("fedcba9876543210fedcba9876543210")
)

func testClaims(exp time.Time) securetoken.Claims {
	return securetoken.Claims{
		Purpose:   "email_confirm",
		CompanyID: uuid.New(),
		UserID:    uuid.New(),
		ExpiresAt: exp,
	}
}

func TestSignAndVerify(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := securetoken.New([][]byte{testKey}, func() time.Time { return now })
	require.NoError(t, err)

	claims := testClaims(now.Add(time.Hour))
	token, err := codec.Sign(claims)
	require.NoError(t, err)

	verified, err := codec.Verify(token, "email_confirm")
	require.NoError(t, err)
	assert.Equal(t, claims.Purpose, verified.Purpose)
	assert.Equal(t, claims.CompanyID, verified.CompanyID)
	assert.Equal(t, claims.UserID, verified.UserID)
	assert.True(t, claims.ExpiresAt.Equal(verified.ExpiresAt))
}

func TestVerifyRejectsExpired(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := securetoken.New([][]byte{testKey}, func() time.Time { return now })
	require.NoError(t, err)

	token, err := codec.Sign(testClaims(now.Add(-time.Second)))
	require.NoError(t, err)

	_, err = codec.Verify(token, "email_confirm")
	require.ErrorIs(t, err, securetoken.ErrExpired)
}

func TestVerifyRejectsWrongPurpose(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := securetoken.New([][]byte{testKey}, func() time.Time { return now })
	require.NoError(t, err)

	token, err := codec.Sign(testClaims(now.Add(time.Hour)))
	require.NoError(t, err)

	_, err = codec.Verify(token, "password_reset")
	require.ErrorIs(t, err, securetoken.ErrWrongPurpose)
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := securetoken.New([][]byte{testKey}, func() time.Time { return now })
	require.NoError(t, err)

	token, err := codec.Sign(testClaims(now.Add(time.Hour)))
	require.NoError(t, err)

	payload, signature, ok := strings.Cut(token, ".")
	require.True(t, ok)

	t.Run("tampered payload", func(t *testing.T) {
		t.Parallel()

		tampered := "x" + payload + "." + signature
		_, err := codec.Verify(tampered, "email_confirm")
		require.ErrorIs(t, err, securetoken.ErrInvalidSignature)
	})

	t.Run("tampered signature", func(t *testing.T) {
		t.Parallel()

		tampered := payload + "." + "x" + signature
		_, err := codec.Verify(tampered, "email_confirm")
		require.ErrorIs(t, err, securetoken.ErrInvalidSignature)
	})
}

func TestVerifyRejectsMalformed(t *testing.T) {
	t.Parallel()

	codec, err := securetoken.New([][]byte{testKey}, nil)
	require.NoError(t, err)

	for _, token := range []string{"", "abc", "a.b.c", ".", "payload.", ".signature", "!!!.???"} {
		_, err := codec.Verify(token, "email_confirm")
		require.Error(t, err, "token %q", token)
	}
}

func TestKeyRotation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	claims := testClaims(now.Add(time.Hour))

	oldCodec, err := securetoken.New([][]byte{testPreviousKey}, func() time.Time { return now })
	require.NoError(t, err)
	oldToken, err := oldCodec.Sign(claims)
	require.NoError(t, err)

	rotatedCodec, err := securetoken.New([][]byte{testKey, testPreviousKey}, func() time.Time { return now })
	require.NoError(t, err)

	verified, err := rotatedCodec.Verify(oldToken, "email_confirm")
	require.NoError(t, err)
	assert.Equal(t, claims.CompanyID, verified.CompanyID)

	newToken, err := rotatedCodec.Sign(claims)
	require.NoError(t, err)
	_, err = oldCodec.Verify(newToken, "email_confirm")
	require.ErrorIs(t, err, securetoken.ErrInvalidSignature)
}

func TestSignRejectsInvalidClaims(t *testing.T) {
	t.Parallel()

	codec, err := securetoken.New([][]byte{testKey}, nil)
	require.NoError(t, err)
	now := time.Now()

	cases := []securetoken.Claims{
		{},
		{Purpose: "p", CompanyID: uuid.New(), UserID: uuid.New()},
		{Purpose: "", CompanyID: uuid.New(), UserID: uuid.New(), ExpiresAt: now},
		{Purpose: "p", UserID: uuid.New(), ExpiresAt: now},
		{Purpose: "p", CompanyID: uuid.New(), ExpiresAt: now},
	}

	for _, claims := range cases {
		_, err := codec.Sign(claims)
		require.ErrorIs(t, err, securetoken.ErrInvalidClaims)
	}
}

func TestNewRejectsInvalidKeys(t *testing.T) {
	t.Parallel()

	_, err := securetoken.New(nil, nil)
	require.ErrorIs(t, err, securetoken.ErrInvalidKey)

	_, err = securetoken.New([][]byte{testKey, nil}, nil)
	require.ErrorIs(t, err, securetoken.ErrInvalidKey)
}
