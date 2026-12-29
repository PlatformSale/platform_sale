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

func TestNewBusinessLine(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	companyID := uuid.New()

	t.Run("normalizes fields", func(t *testing.T) {
		t.Parallel()

		l, err := company.NewBusinessLine(companyID, "  Development  ", now)
		require.NoError(t, err)

		assert.Equal(t, uuid.Nil, l.ID)
		assert.Equal(t, companyID, l.CompanyID)
		assert.Equal(t, "Development", l.Name)
		assert.Equal(t, company.BusinessLineStateActive, l.State)
		assert.Equal(t, now.UTC(), l.CreatedAt)
		assert.Equal(t, now.UTC(), l.UpdatedAt)
	})

	t.Run("accepts maximum length name", func(t *testing.T) {
		t.Parallel()

		name := strings.Repeat("a", company.MaxNameLength)
		l, err := company.NewBusinessLine(companyID, name, now)
		require.NoError(t, err)
		assert.Equal(t, name, l.Name)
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
			_, err := company.NewBusinessLine(companyID, name, now)
			require.ErrorIs(t, err, company.ErrInvalidBusinessLineName, "name %q", name)
		}
	})
}

func TestBusinessLineRename(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	createdAt := now.Add(-time.Hour)

	t.Run("normalizes name and updates timestamp", func(t *testing.T) {
		t.Parallel()

		l, err := company.NewBusinessLine(uuid.New(), "Main", createdAt)
		require.NoError(t, err)

		require.NoError(t, l.Rename("  Retail  ", now))
		assert.Equal(t, "Retail", l.Name)
		assert.Equal(t, now.UTC(), l.UpdatedAt)
		assert.Equal(t, createdAt.UTC(), l.CreatedAt)
	})

	t.Run("rejects invalid names", func(t *testing.T) {
		t.Parallel()

		l, err := company.NewBusinessLine(uuid.New(), "Main", createdAt)
		require.NoError(t, err)

		for _, name := range []string{"", "   ", strings.Repeat("a", company.MaxNameLength+1), "bad\nname"} {
			err := l.Rename(name, now)
			require.ErrorIs(t, err, company.ErrInvalidBusinessLineName, "name %q", name)
		}
		assert.Equal(t, "Main", l.Name)
		assert.Equal(t, createdAt.UTC(), l.UpdatedAt)
	})

	t.Run("keeps timestamp for unchanged name", func(t *testing.T) {
		t.Parallel()

		l, err := company.NewBusinessLine(uuid.New(), "Main", createdAt)
		require.NoError(t, err)

		require.NoError(t, l.Rename("  Main  ", now))
		assert.Equal(t, "Main", l.Name)
		assert.Equal(t, createdAt.UTC(), l.UpdatedAt)
	})
}
