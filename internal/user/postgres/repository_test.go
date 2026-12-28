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
	"github.com/PlatformSale/platform_sale/internal/user"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
)

type testRepositories struct {
	companies *companypostgres.Repository
	users     *userpostgres.Repository
}

func setupRepositories(t *testing.T) testRepositories {
	t.Helper()

	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST is not set; skipping postgres integration test")
	}

	cfg, err := config.Load()
	require.NoError(t, err)

	ctx := context.Background()
	baseDSN := cfg.Database.DSN()
	schema := fmt.Sprintf("user_test_%d", time.Now().UnixNano())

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

	return testRepositories{
		companies: companypostgres.NewRepository(pool),
		users:     userpostgres.NewRepository(pool),
	}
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

func createCompany(t *testing.T, repository *companypostgres.Repository, name, domain string) *company.Company {
	t.Helper()

	now := time.Now().UTC()
	created, err := repository.Create(context.Background(), company.Company{
		Name:      name,
		Domain:    domain,
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return created
}

func TestRepositoryCreateAndFetch(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	acme := createCompany(t, repos.companies, "Acme Ltd", "acme.example.com")

	created, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateActive,
		Email:     "user@acme.example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, acme.ID, created.CompanyID)
	assert.Equal(t, "user@acme.example.com", created.Email)
	assert.Equal(t, user.StateActive, created.State)
	assert.True(t, now.Equal(created.CreatedAt))
	assert.True(t, now.Equal(created.UpdatedAt))

	foundByID, err := repos.users.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByID.ID)
	assert.Equal(t, created.CompanyID, foundByID.CompanyID)
	assert.Equal(t, created.Email, foundByID.Email)
	assert.Equal(t, user.StateActive, foundByID.State)
	assert.True(t, created.CreatedAt.Equal(foundByID.CreatedAt))
	assert.True(t, created.UpdatedAt.Equal(foundByID.UpdatedAt))

	foundByEmail, err := repos.users.GetByCompanyAndEmail(ctx, acme.ID, "USER@ACME.EXAMPLE.COM")
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByEmail.ID)
}

func TestRepositoryListByCompanyAndIDs(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	other := createCompany(t, repos.companies, "Other", "other.example.com")

	first, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateActive,
		Email:     "first@acme.example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	second, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateActive,
		Email:     "second@acme.example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	foreign, err := repos.users.Create(ctx, user.User{
		CompanyID: other.ID,
		State:     user.StateActive,
		Email:     "foreign@other.example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	found, err := repos.users.ListByCompanyAndIDs(ctx, acme.ID, []uuid.UUID{first.ID, foreign.ID, uuid.New()})
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, first.ID, found[0].ID)
	assert.Equal(t, "first@acme.example.com", found[0].Email)

	found, err = repos.users.ListByCompanyAndIDs(ctx, acme.ID, []uuid.UUID{first.ID, second.ID})
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID}, []uuid.UUID{found[0].ID, found[1].ID})

	found, err = repos.users.ListByCompanyAndIDs(ctx, other.ID, []uuid.UUID{first.ID})
	require.NoError(t, err)
	assert.Empty(t, found)

	found, err = repos.users.ListByCompanyAndIDs(ctx, acme.ID, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestRepositoryCreateDuplicateEmail(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Now().UTC()

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	other := createCompany(t, repos.companies, "Other", "other.example.com")

	_, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateInactive,
		Email:     "dup@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	_, err = repos.users.Create(ctx, user.User{
		CompanyID: other.ID,
		State:     user.StateInactive,
		Email:     "DUP@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	duplicate, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateInactive,
		Email:     "DUP@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.ErrorIs(t, err, user.ErrEmailTaken)
	assert.Nil(t, duplicate)
}

func TestRepositoryCreateMissingCompany(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Now().UTC()

	created, err := repos.users.Create(ctx, user.User{
		CompanyID: uuid.New(),
		State:     user.StateInactive,
		Email:     "user@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.ErrorIs(t, err, user.ErrCompanyNotFound)
	assert.Nil(t, created)
}

func TestRepositoryUpdateState(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	created, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		Email:     "user@acme.example.com",
		State:     user.StateInactive,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	require.NoError(t, err)

	updated, err := repos.users.UpdateState(ctx, created.ID, user.StateInactive, user.StateActive, updatedAt)
	require.NoError(t, err)
	assert.Equal(t, user.StateActive, updated.State)
	assert.True(t, createdAt.Equal(updated.CreatedAt))
	assert.True(t, updatedAt.Equal(updated.UpdatedAt))

	stale, err := repos.users.UpdateState(ctx, created.ID, user.StateInactive, user.StateActive, updatedAt)
	require.ErrorIs(t, err, user.ErrStateConflict)
	assert.Nil(t, stale)

	_, err = repos.users.UpdateState(ctx, uuid.New(), user.StateInactive, user.StateActive, updatedAt)
	require.ErrorIs(t, err, user.ErrNotFound)
}

func TestRepositoryNotFound(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()

	_, err := repos.users.GetByID(ctx, uuid.New())
	require.ErrorIs(t, err, user.ErrNotFound)

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	_, err = repos.users.GetByCompanyAndEmail(ctx, acme.ID, "missing@example.com")
	require.ErrorIs(t, err, user.ErrNotFound)
}

func TestRepositoryListByCompany(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	other := createCompany(t, repos.companies, "Other", "other.example.com")

	users, err := repos.users.ListByCompany(ctx, acme.ID, 10, 0)
	require.NoError(t, err)
	assert.Empty(t, users)

	older := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	first, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateInactive,
		Email:     "old@acme.example.com",
		CreatedAt: older,
		UpdatedAt: older,
	})
	require.NoError(t, err)

	second, err := repos.users.Create(ctx, user.User{
		CompanyID: acme.ID,
		State:     user.StateInactive,
		Email:     "new@acme.example.com",
		CreatedAt: newer,
		UpdatedAt: newer,
	})
	require.NoError(t, err)

	_, err = repos.users.Create(ctx, user.User{
		CompanyID: other.ID,
		State:     user.StateInactive,
		Email:     "user@other.example.com",
		CreatedAt: newer,
		UpdatedAt: newer,
	})
	require.NoError(t, err)

	users, err = repos.users.ListByCompany(ctx, acme.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, users, 2)
	assert.Equal(t, second.ID, users[0].ID)
	assert.Equal(t, first.ID, users[1].ID)

	page, err := repos.users.ListByCompany(ctx, acme.ID, 1, 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, first.ID, page[0].ID)
}
