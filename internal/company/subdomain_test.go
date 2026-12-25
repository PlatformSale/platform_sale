package company_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
)

func TestNormalizeSubdomain(t *testing.T) {
	t.Parallel()

	t.Run("normalizes valid subdomains", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			raw  string
			want string
		}{
			{raw: "acme", want: "acme"},
			{raw: "  AcMe  ", want: "acme"},
			{raw: "acme-1", want: "acme-1"},
			{raw: "a", want: "a"},
			{raw: strings.Repeat("a", company.MaxSubdomainLength), want: strings.Repeat("a", company.MaxSubdomainLength)},
		}

		for _, tc := range cases {
			got, err := company.NormalizeSubdomain(tc.raw)
			require.NoError(t, err, "subdomain %q", tc.raw)
			assert.Equal(t, tc.want, got)
		}
	})

	t.Run("rejects invalid subdomains", func(t *testing.T) {
		t.Parallel()

		cases := []string{
			"",
			"   ",
			"acme.example.com",
			"acme.",
			".acme",
			"-acme",
			"acme-",
			"ac me",
			"ac_me",
			"acme:8080",
			"acme/path",
			"пример",
			"xn--e1afmkfd",
			strings.Repeat("a", company.MaxSubdomainLength+1),
		}

		for _, raw := range cases {
			_, err := company.NormalizeSubdomain(raw)
			require.ErrorIs(t, err, company.ErrInvalidDomain, "subdomain %q", raw)
		}
	})

	t.Run("rejects reserved subdomains", func(t *testing.T) {
		t.Parallel()

		for _, raw := range []string{"www", "WWW", " api ", "admin", "office", "welcome", "join", "mail", "localhost"} {
			_, err := company.NormalizeSubdomain(raw)
			require.ErrorIs(t, err, company.ErrSubdomainReserved, "subdomain %q", raw)
		}
	})
}
