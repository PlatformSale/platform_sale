package company_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
)

func TestNew(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))

	t.Run("normalizes fields", func(t *testing.T) {
		t.Parallel()

		c, err := company.New("  Acme Ltd  ", "  ACME.Example.COM. ", now)
		require.NoError(t, err)

		assert.Equal(t, "Acme Ltd", c.Name)
		assert.Equal(t, "acme.example.com", c.Domain)
		assert.Equal(t, company.StatePending, c.State)
		assert.Equal(t, now.UTC(), c.CreatedAt)
		assert.Equal(t, now.UTC(), c.UpdatedAt)
		assert.Equal(t, uuid.Nil, c.ID)
	})

	t.Run("converts internationalized domain to punycode", func(t *testing.T) {
		t.Parallel()

		c, err := company.New("Компания", "Пример.РФ", now)
		require.NoError(t, err)

		assert.Equal(t, "Компания", c.Name)
		assert.Equal(t, "xn--e1afmkfd.xn--p1ai", c.Domain)
	})

	t.Run("accepts maximum lengths", func(t *testing.T) {
		t.Parallel()

		name := strings.Repeat("a", company.MaxNameLength)
		domain := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." +
			strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
		require.Len(t, domain, company.MaxDomainLength)

		c, err := company.New(name, domain, now)
		require.NoError(t, err)
		assert.Equal(t, name, c.Name)
		assert.Equal(t, domain, c.Domain)
	})

	t.Run("rejects invalid names", func(t *testing.T) {
		t.Parallel()

		cases := []string{
			"",
			"   ",
			strings.Repeat("a", company.MaxNameLength+1),
			"bad\x00name",
			"bad\nname",
			string([]byte{0xff, 0xfe}),
		}

		for _, name := range cases {
			_, err := company.New(name, "acme.example.com", now)
			require.ErrorIs(t, err, company.ErrInvalidName, "name %q", name)
		}
	})

	t.Run("rejects invalid domains", func(t *testing.T) {
		t.Parallel()

		cases := []string{
			"",
			"   ",
			"https://example.com",
			"example.com:8080",
			"example.com/path",
			"user@example.com",
			"exa mple.com",
			"-bad.example.com",
			"bad-.example.com",
			"bad..example.com",
			strings.Repeat("a", 64) + ".example.com",
			strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." +
				strings.Repeat("c", 63) + "." + strings.Repeat("d", 62),
		}

		for _, domain := range cases {
			_, err := company.New("Acme", domain, now)
			require.ErrorIs(t, err, company.ErrInvalidDomain, "domain %q", domain)
		}
	})
}
