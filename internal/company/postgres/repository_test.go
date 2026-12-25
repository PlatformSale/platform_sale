package postgres_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func setupRepository(t *testing.T) *companypostgres.Repository {
	t.Helper()

	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST is not set; skipping postgres integration test")
	}

	cfg, err := config.Load()
	require.NoError(t, err)

	ctx := context.Background()
	baseDSN := cfg.Database.DSN()
	schema := fmt.Sprintf("company_test_%d", time.Now().UnixNano())

	adminPool, err := platformpostgres.NewPool(ctx, baseDSN)
	require.NoError(t, err)

	quotedSchema := pgx.Identifier{schema}.Sanitize()
	_, err = adminPool.Exec(ctx, "CREATE SCHEMA "+quotedSchema)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), "DROP SCHEMA "+quotedSchema+" CASCADE")
		adminPool.Close()
	})

	testDSN, err := withSearchPath(baseDSN, schema)
	require.NoError(t, err)
	require.NoError(t, platformpostgres.Migrate(testDSN))

	pool, err := platformpostgres.NewPool(ctx, testDSN)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return companypostgres.NewRepository(pool)
}

func withSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}

	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()

	return u.String(), nil
}

func TestRepositoryCreateAndFetch(t *testing.T) {
	repository := setupRepository(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	created, err := repository.Create(ctx, company.Company{
		Name:      "Acme Ltd",
		Domain:    "acme.example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, "Acme Ltd", created.Name)
	assert.Equal(t, "acme.example.com", created.Domain)
	assert.Equal(t, company.StateInactive, created.State)
	assert.True(t, now.Equal(created.CreatedAt))
	assert.True(t, now.Equal(created.UpdatedAt))

	foundByID, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByID.ID)
	assert.Equal(t, created.Name, foundByID.Name)
	assert.Equal(t, created.Domain, foundByID.Domain)
	assert.Equal(t, company.StateInactive, foundByID.State)
	assert.True(t, created.CreatedAt.Equal(foundByID.CreatedAt))
	assert.True(t, created.UpdatedAt.Equal(foundByID.UpdatedAt))

	foundByDomain, err := repository.GetByDomain(ctx, "ACME.EXAMPLE.COM")
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByDomain.ID)
	assert.Equal(t, company.StateInactive, foundByDomain.State)
}

func TestRepositoryCreateDuplicateDomain(t *testing.T) {
	repository := setupRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()

	_, err := repository.Create(ctx, company.Company{
		Name:      "First",
		Domain:    "dup.example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	second, err := repository.Create(ctx, company.Company{
		Name:      "Second",
		Domain:    "DUP.example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.ErrorIs(t, err, company.ErrDomainTaken)
	assert.Nil(t, second)
}

func TestRepositoryNotFound(t *testing.T) {
	repository := setupRepository(t)
	ctx := context.Background()

	_, err := repository.GetByID(ctx, uuid.New())
	require.ErrorIs(t, err, company.ErrNotFound)

	_, err = repository.GetByDomain(ctx, "missing.example.com")
	require.ErrorIs(t, err, company.ErrNotFound)
}

func TestRepositoryList(t *testing.T) {
	repository := setupRepository(t)
	ctx := context.Background()

	companies, err := repository.List(ctx, 10, 0)
	require.NoError(t, err)
	assert.Empty(t, companies)

	older := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	first, err := repository.Create(ctx, company.Company{
		Name:      "Old",
		Domain:    "old.example.com",
		State:     company.StateInactive,
		CreatedAt: older,
		UpdatedAt: older,
	})
	require.NoError(t, err)

	second, err := repository.Create(ctx, company.Company{
		Name:      "New",
		Domain:    "new.example.com",
		State:     company.StateInactive,
		CreatedAt: newer,
		UpdatedAt: newer,
	})
	require.NoError(t, err)

	companies, err = repository.List(ctx, 10, 0)
	require.NoError(t, err)
	require.Len(t, companies, 2)
	assert.Equal(t, second.ID, companies[0].ID)
	assert.Equal(t, first.ID, companies[1].ID)

	page, err := repository.List(ctx, 1, 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, first.ID, page[0].ID)
}

func TestRepositoryUpdateState(t *testing.T) {
	repository := setupRepository(t)
	ctx := context.Background()
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	created, err := repository.Create(ctx, company.Company{
		Name:      "Acme",
		Domain:    "acme.example.com",
		State:     company.StateInactive,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	require.NoError(t, err)

	updated, err := repository.UpdateState(ctx, created.ID, company.StateInactive, company.StateActive, updatedAt)
	require.NoError(t, err)
	assert.Equal(t, company.StateActive, updated.State)
	assert.True(t, createdAt.Equal(updated.CreatedAt))
	assert.True(t, updatedAt.Equal(updated.UpdatedAt))

	stale, err := repository.UpdateState(ctx, created.ID, company.StateInactive, company.StateActive, updatedAt)
	require.ErrorIs(t, err, company.ErrStateConflict)
	assert.Nil(t, stale)

	_, err = repository.UpdateState(ctx, uuid.New(), company.StateInactive, company.StateActive, updatedAt)
	require.ErrorIs(t, err, company.ErrNotFound)
}
