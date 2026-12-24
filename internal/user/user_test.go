package user_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/user"
)

func TestNew(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	companyID := uuid.New()

	t.Run("normalizes fields", func(t *testing.T) {
		t.Parallel()

		u, err := user.New(companyID, "  User@Example.COM.  ", now)
		require.NoError(t, err)

		assert.Equal(t, companyID, u.CompanyID)
		assert.Equal(t, "user@example.com", u.Email)
		assert.Equal(t, user.StateInactive, u.State)
		assert.Equal(t, now.UTC(), u.CreatedAt)
		assert.Equal(t, now.UTC(), u.UpdatedAt)
		assert.Equal(t, uuid.Nil, u.ID)
	})

	t.Run("converts internationalized domain to punycode", func(t *testing.T) {
		t.Parallel()

		u, err := user.New(companyID, "User@Пример.РФ", now)
		require.NoError(t, err)

		assert.Equal(t, "user@xn--e1afmkfd.xn--p1ai", u.Email)
	})

	t.Run("accepts maximum lengths", func(t *testing.T) {
		t.Parallel()

		local := strings.Repeat("a", user.MaxLocalPartLength)
		domain := strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
		email := local + "@" + domain
		require.Len(t, email, user.MaxEmailLength)

		u, err := user.New(companyID, email, now)
		require.NoError(t, err)
		assert.Equal(t, email, u.Email)
	})

	t.Run("rejects empty company id", func(t *testing.T) {
		t.Parallel()

		_, err := user.New(uuid.Nil, "user@example.com", now)
		require.ErrorIs(t, err, user.ErrInvalidCompanyID)
	})

	t.Run("rejects invalid emails", func(t *testing.T) {
		t.Parallel()

		cases := []string{
			"",
			"   ",
			"plainaddress",
			"@example.com",
			"user@",
			"user@@example.com",
			"user name@example.com",
			"Name <user@example.com>",
			"user@example.com:8080",
			"user@example.com/path",
			"user@-bad.example.com",
			"user@bad..example.com",
			strings.Repeat("a", user.MaxLocalPartLength+1) + "@example.com",
			strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." +
				strings.Repeat("c", 63) + "." + strings.Repeat("d", 62),
			"user\x00@example.com",
			"user\n@example.com",
			string([]byte{0xff, 0xfe}),
		}

		for _, email := range cases {
			_, err := user.New(companyID, email, now)
			require.ErrorIs(t, err, user.ErrInvalidEmail, "email %q", email)
		}
	})
}
