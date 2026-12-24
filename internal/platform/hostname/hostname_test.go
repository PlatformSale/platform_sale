package hostname_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

func TestNormalize(t *testing.T) {
	t.Parallel()

	t.Run("normalizes hostname", func(t *testing.T) {
		t.Parallel()

		got, err := hostname.Normalize("  ACME.Example.COM. ")
		require.NoError(t, err)
		assert.Equal(t, "acme.example.com", got)
	})

	t.Run("converts internationalized hostname to punycode", func(t *testing.T) {
		t.Parallel()

		got, err := hostname.Normalize("Пример.РФ")
		require.NoError(t, err)
		assert.Equal(t, "xn--e1afmkfd.xn--p1ai", got)
	})

	t.Run("rejects invalid hostnames", func(t *testing.T) {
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

		for _, raw := range cases {
			_, err := hostname.Normalize(raw)
			require.ErrorIs(t, err, hostname.ErrInvalid, "hostname %q", raw)
		}
	})
}
