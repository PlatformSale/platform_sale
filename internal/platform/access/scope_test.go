package access_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

func TestScope(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	lineID := uuid.New()

	t.Run("company wide", func(t *testing.T) {
		t.Parallel()

		scope, err := access.NewScope(companyID, nil)
		require.NoError(t, err)
		assert.Equal(t, companyID, scope.CompanyID)
		assert.Nil(t, scope.BusinessLineID)
		assert.True(t, scope.IsCompanyWide())
		assert.NoError(t, scope.Validate())
	})

	t.Run("business line scoped", func(t *testing.T) {
		t.Parallel()

		scope, err := access.NewScope(companyID, &lineID)
		require.NoError(t, err)
		assert.Equal(t, companyID, scope.CompanyID)
		require.NotNil(t, scope.BusinessLineID)
		assert.Equal(t, lineID, *scope.BusinessLineID)
		assert.False(t, scope.IsCompanyWide())
		assert.NoError(t, scope.Validate())
	})

	t.Run("requires company id", func(t *testing.T) {
		t.Parallel()

		_, err := access.NewScope(uuid.Nil, nil)
		require.ErrorIs(t, err, access.ErrInvalidScope)
	})

	t.Run("rejects nil business line uuid", func(t *testing.T) {
		t.Parallel()

		nilID := uuid.Nil
		_, err := access.NewScope(companyID, &nilID)
		require.ErrorIs(t, err, access.ErrInvalidScope)
	})
}
