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

	ctx := t.Context()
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

func seedCompany(t *testing.T, ctx context.Context, repository *companypostgres.Repository) company.Company {
	t.Helper()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	created, err := repository.Create(ctx, company.Company{
		Name:      "Acme",
		Domain:    "acme.example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return *created
}

func seedCompanyWithDomain(t *testing.T, ctx context.Context, repository *companypostgres.Repository, domain string) company.Company {
	t.Helper()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	created, err := repository.Create(ctx, company.Company{
		Name:      "Acme " + domain,
		Domain:    domain,
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return *created
}

func TestRepositoryCreateAndFetch(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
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
	ctx := t.Context()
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
	ctx := t.Context()

	_, err := repository.GetByID(ctx, uuid.New())
	require.ErrorIs(t, err, company.ErrNotFound)

	_, err = repository.GetByDomain(ctx, "missing.example.com")
	require.ErrorIs(t, err, company.ErrNotFound)
}

func TestRepositoryList(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()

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
	ctx := t.Context()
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

func TestRepositoryBusinessLineCreateAndFetch(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	created, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Development",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, c.ID, created.CompanyID)
	assert.Equal(t, "Development", created.Name)
	assert.Equal(t, company.BusinessLineStateActive, created.State)
	assert.True(t, now.Equal(created.CreatedAt))
	assert.True(t, now.Equal(created.UpdatedAt))

	found, err := repository.GetBusinessLineByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, c.ID, found.CompanyID)
	assert.Equal(t, company.BusinessLineStateActive, found.State)
}

func TestRepositoryBusinessLineDefaultAndList(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	older := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	first, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Main",
		State:     company.BusinessLineStateActive,
		CreatedAt: older,
		UpdatedAt: older,
	})
	require.NoError(t, err)

	second, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Production",
		State:     company.BusinessLineStateActive,
		CreatedAt: newer,
		UpdatedAt: newer,
	})
	require.NoError(t, err)

	otherCompany := seedCompanyWithDomain(t, ctx, repository, "other.example.com")
	_, err = repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: otherCompany.ID,
		Name:      "Other",
		State:     company.BusinessLineStateActive,
		CreatedAt: newer,
		UpdatedAt: newer,
	})
	require.NoError(t, err)

	lines, err := repository.ListBusinessLinesByCompany(ctx, c.ID)
	require.NoError(t, err)
	require.Len(t, lines, 2)
	assert.Equal(t, first.ID, lines[0].ID)
	assert.Equal(t, second.ID, lines[1].ID)

	def, err := repository.GetDefaultBusinessLine(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, first.ID, def.ID)

	otherDef, err := repository.GetDefaultBusinessLine(ctx, otherCompany.ID)
	require.NoError(t, err)
	assert.Equal(t, otherCompany.ID, otherDef.CompanyID)
	assert.Equal(t, "Other", otherDef.Name)

	emptyCompany := seedCompanyWithDomain(t, ctx, repository, "empty.example.com")
	_, err = repository.GetDefaultBusinessLine(ctx, emptyCompany.ID)
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
}

func TestRepositoryBusinessLineUpdateState(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	created, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Development",
		State:     company.BusinessLineStateActive,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	require.NoError(t, err)

	archived, err := repository.UpdateBusinessLineState(ctx, created.ID, c.ID, company.BusinessLineStateActive, company.BusinessLineStateArchived, updatedAt)
	require.NoError(t, err)
	assert.Equal(t, company.BusinessLineStateArchived, archived.State)
	assert.True(t, updatedAt.Equal(archived.UpdatedAt))

	stale, err := repository.UpdateBusinessLineState(ctx, created.ID, c.ID, company.BusinessLineStateActive, company.BusinessLineStateArchived, updatedAt)
	require.ErrorIs(t, err, company.ErrBusinessLineStateConflict)
	assert.Nil(t, stale)

	otherCompany := seedCompanyWithDomain(t, ctx, repository, "other.example.com")
	crossCompany, err := repository.UpdateBusinessLineState(ctx, created.ID, otherCompany.ID, company.BusinessLineStateActive, company.BusinessLineStateArchived, updatedAt)
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
	assert.Nil(t, crossCompany)

	_, err = repository.UpdateBusinessLineState(ctx, uuid.New(), c.ID, company.BusinessLineStateActive, company.BusinessLineStateArchived, updatedAt)
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
}

func TestRepositoryBusinessLineActiveNameUnique(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	_, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Retail",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	duplicate, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "RETAIL",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.ErrorIs(t, err, company.ErrBusinessLineNameTaken)
	assert.Nil(t, duplicate)

	archived, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "retail",
		State:     company.BusinessLineStateArchived,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	_, err = repository.UpdateBusinessLineState(
		ctx,
		archived.ID,
		c.ID,
		company.BusinessLineStateArchived,
		company.BusinessLineStateActive,
		now.Add(time.Hour),
	)
	require.ErrorIs(t, err, company.ErrBusinessLineNameTaken)

	otherCompany := seedCompanyWithDomain(t, ctx, repository, "other.example.com")
	other, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: otherCompany.ID,
		Name:      "Retail",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)
	assert.Equal(t, otherCompany.ID, other.CompanyID)
}

func TestRepositoryBusinessLineUpdateName(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	createdAt := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	created, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Retail",
		State:     company.BusinessLineStateActive,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	require.NoError(t, err)

	renamed, err := repository.UpdateBusinessLineName(ctx, company.BusinessLine{
		ID:        created.ID,
		CompanyID: c.ID,
		Name:      "Wholesale",
		UpdatedAt: updatedAt,
	}, &createdAt)
	require.NoError(t, err)
	assert.Equal(t, "Wholesale", renamed.Name)
	assert.True(t, updatedAt.Equal(renamed.UpdatedAt))

	stale, err := repository.UpdateBusinessLineName(ctx, company.BusinessLine{
		ID:        created.ID,
		CompanyID: c.ID,
		Name:      "Other",
		UpdatedAt: updatedAt.Add(time.Hour),
	}, &createdAt)
	require.ErrorIs(t, err, company.ErrBusinessLineUpdateConflict)
	assert.Nil(t, stale)

	second, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Production",
		State:     company.BusinessLineStateActive,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	require.NoError(t, err)

	taken, err := repository.UpdateBusinessLineName(ctx, company.BusinessLine{
		ID:        second.ID,
		CompanyID: c.ID,
		Name:      "WHOLESALE",
		UpdatedAt: updatedAt,
	}, nil)
	require.ErrorIs(t, err, company.ErrBusinessLineNameTaken)
	assert.Nil(t, taken)

	otherCompany := seedCompanyWithDomain(t, ctx, repository, "other.example.com")
	crossCompany, err := repository.UpdateBusinessLineName(ctx, company.BusinessLine{
		ID:        created.ID,
		CompanyID: otherCompany.ID,
		Name:      "Other",
		UpdatedAt: updatedAt,
	}, nil)
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
	assert.Nil(t, crossCompany)

	missing, err := repository.GetBusinessLineByIDForCompany(ctx, created.ID, otherCompany.ID)
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
	assert.Nil(t, missing)
}

func TestRepositoryBusinessLineLockActive(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()
	c := seedCompany(t, ctx, repository)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	active, err := repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Main",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	_, err = repository.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Old",
		State:     company.BusinessLineStateArchived,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	ids, err := repository.LockActiveBusinessLinesByCompany(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{active.ID}, ids)
}

func TestRepositoryBusinessLineNotFound(t *testing.T) {
	repository := setupRepository(t)
	ctx := t.Context()

	_, err := repository.GetBusinessLineByID(ctx, uuid.New())
	require.ErrorIs(t, err, company.ErrBusinessLineNotFound)
}
