package postgres_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/customer"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
)

func TestRepositoryGetByIDScopedByBusinessLine(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	otherLine := seedBusinessLine(t, ctx, pool, tn.company.ID)

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "7701234567")

	t.Run("company wide finds customer", func(t *testing.T) {
		found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
		require.NoError(t, err)
		assert.Equal(t, created.ID, found.ID)
		require.NotNil(t, found.Company)
		assert.Equal(t, "Acme Ltd", found.Company.LegalName)
	})

	t.Run("own business line finds customer", func(t *testing.T) {
		lineID := tn.businessLine.ID
		found, err := repository.GetByID(ctx, created.ID, access.Scope{
			CompanyID:      tn.company.ID,
			BusinessLineID: &lineID,
		})
		require.NoError(t, err)
		assert.Equal(t, created.ID, found.ID)
	})

	t.Run("another business line returns not found", func(t *testing.T) {
		lineID := otherLine.ID
		_, err := repository.GetByID(ctx, created.ID, access.Scope{
			CompanyID:      tn.company.ID,
			BusinessLineID: &lineID,
		})
		require.ErrorIs(t, err, customer.ErrNotFound)
	})

	t.Run("another company returns not found", func(t *testing.T) {
		lineID := tn.businessLine.ID
		_, err := repository.GetByID(ctx, created.ID, access.Scope{
			CompanyID:      uuid.New(),
			BusinessLineID: &lineID,
		})
		require.ErrorIs(t, err, customer.ErrNotFound)
	})

	t.Run("invalid scope is rejected", func(t *testing.T) {
		_, err := repository.GetByID(ctx, created.ID, access.Scope{})
		require.ErrorIs(t, err, access.ErrInvalidScope)
	})
}
