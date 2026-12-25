package csrf_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
)

var (
	testKey         = []byte("0123456789abcdef0123456789abcdef")
	testPreviousKey = []byte("fedcba9876543210fedcba9876543210")
)

func TestIssueAndCheck(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := csrf.New([][]byte{testKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)

	value, err := codec.Issue()
	require.NoError(t, err)
	assert.NotEmpty(t, value)
	assert.Equal(t, time.Hour, codec.TTL())

	require.NoError(t, codec.Check(value, value))
	require.NoError(t, codec.Verify(value))
}

func TestIssueGeneratesUniqueValues(t *testing.T) {
	t.Parallel()

	codec, err := csrf.New([][]byte{testKey}, time.Hour, nil)
	require.NoError(t, err)

	first, err := codec.Issue()
	require.NoError(t, err)
	second, err := codec.Issue()
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
}

func TestCheckRejectsMismatchAndMissing(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := csrf.New([][]byte{testKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)

	first, err := codec.Issue()
	require.NoError(t, err)
	second, err := codec.Issue()
	require.NoError(t, err)

	require.ErrorIs(t, codec.Check(first, second), csrf.ErrMismatch)
	require.ErrorIs(t, codec.Check("", first), csrf.ErrMissing)
	require.ErrorIs(t, codec.Check(first, ""), csrf.ErrMissing)
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := csrf.New([][]byte{testKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)

	value, err := codec.Issue()
	require.NoError(t, err)
	parts := strings.Split(value, ".")
	require.Len(t, parts, 3)

	tampered := "x" + parts[0] + "." + parts[1] + "." + parts[2]
	require.ErrorIs(t, codec.Verify(tampered), csrf.ErrInvalidSignature)

	for _, malformed := range []string{"", "abc", "a.b", "a.b.c.d", "..", "a..c"} {
		require.Error(t, codec.Verify(malformed), "value %q", malformed)
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := csrf.New([][]byte{testKey}, time.Minute, func() time.Time { return now })
	require.NoError(t, err)

	value, err := codec.Issue()
	require.NoError(t, err)

	now = now.Add(time.Minute)
	require.ErrorIs(t, codec.Verify(value), csrf.ErrExpired)
}

func TestKeyRotation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	oldCodec, err := csrf.New([][]byte{testPreviousKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)
	value, err := oldCodec.Issue()
	require.NoError(t, err)

	rotatedCodec, err := csrf.New([][]byte{testKey, testPreviousKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)
	require.NoError(t, rotatedCodec.Verify(value))
}

func TestNewRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	_, err := csrf.New(nil, time.Hour, nil)
	require.ErrorIs(t, err, csrf.ErrInvalidKey)

	_, err = csrf.New([][]byte{testKey}, 0, nil)
	require.ErrorIs(t, err, csrf.ErrInvalidTTL)

	_, err = csrf.New([][]byte{testKey}, time.Hour, func() time.Time { return time.Now() })
	require.NoError(t, err)
}
