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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/customer"
	customerpostgres "github.com/PlatformSale/platform_sale/internal/customer/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func setupRepository(t *testing.T) (*customerpostgres.Repository, *pgxpool.Pool) {
	t.Helper()

	pool := setupPool(t)
	return customerpostgres.NewRepository(pool), pool
}

func setupPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST is not set; skipping postgres integration test")
	}
	cfg, err := config.Load()
	require.NoError(t, err)

	ctx := t.Context()
	baseDSN := cfg.Database.DSN()
	schema := fmt.Sprintf("customer_test_%d", time.Now().UnixNano())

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

	return pool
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

type tenant struct {
	company      company.Company
	businessLine company.BusinessLine
}

func seedTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, suffix string) tenant {
	t.Helper()

	companies := companypostgres.NewRepository(pool)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	c, err := companies.Create(ctx, company.Company{
		Name:      "Acme " + suffix,
		Domain:    "acme-" + suffix + ".example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	l, err := companies.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: c.ID,
		Name:      "Online " + suffix,
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return tenant{company: *c, businessLine: *l}
}

func seedBusinessLine(t *testing.T, ctx context.Context, pool *pgxpool.Pool, companyID uuid.UUID) company.BusinessLine {
	t.Helper()

	companies := companypostgres.NewRepository(pool)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	l, err := companies.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: companyID,
		Name:      "Another " + companyID.String(),
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return *l
}

func companyCustomerInput(companyID, businessLineID uuid.UUID, email, taxID string) customer.CreateCompanyInput {
	return customer.CreateCompanyInput{
		CompanyID:          companyID,
		BusinessLineID:     businessLineID,
		Name:               "Acme",
		Email:              email,
		TaxID:              taxID,
		LegalName:          "Acme Ltd",
		LegalNameShort:     "Acme",
		RegistrationNumber: "1234567890",
		CountryCode:        "RU",
	}
}

func mustCompanyCustomer(t *testing.T, tn tenant, email, taxID string, now time.Time) *customer.Customer {
	t.Helper()

	c, err := customer.NewCompanyCustomer(companyCustomerInput(tn.company.ID, tn.businessLine.ID, email, taxID), now)
	require.NoError(t, err)
	return c
}

func companyCustomerInLine(t *testing.T, companyID, businessLineID uuid.UUID, email, taxID string, now time.Time) *customer.Customer {
	t.Helper()

	c, err := customer.NewCompanyCustomer(companyCustomerInput(companyID, businessLineID, email, taxID), now)
	require.NoError(t, err)
	return c
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func createCompanyCustomer(t *testing.T, ctx context.Context, repository *customerpostgres.Repository, tn tenant, email, taxID string) *customer.Customer {
	t.Helper()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c, err := repository.Create(ctx, mustCompanyCustomer(t, tn, email, taxID, now))
	require.NoError(t, err)
	return c
}

func TestRepositoryCreateAndFetchCompanyCustomer(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	created, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "buyer@example.com", "7701234567", now))
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, tn.company.ID, created.CompanyID)
	assert.Equal(t, tn.businessLine.ID, created.BusinessLineID)
	assert.Equal(t, customer.KindCompany, created.Kind)
	assert.Equal(t, "Acme", created.Name)
	assert.Equal(t, "buyer@example.com", created.Email)
	assert.Equal(t, "7701234567", created.TaxID)
	assert.Equal(t, customer.StateActive, created.State)
	assert.True(t, now.Equal(created.CreatedAt))
	assert.True(t, now.Equal(created.UpdatedAt))
	require.NotNil(t, created.Company)
	assert.Equal(t, "Acme Ltd", created.Company.LegalName)
	assert.Equal(t, "RU", created.Company.CountryCode)

	found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, customer.KindCompany, found.Kind)
	require.NotNil(t, found.Company)
	assert.Equal(t, "Acme Ltd", found.Company.LegalName)
	assert.Equal(t, "1234567890", found.Company.RegistrationNumber)
}

func TestRepositoryCreateAndFetchIndividualCustomer(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	birthDate := time.Date(1990, 5, 1, 0, 0, 0, 0, time.UTC)

	c, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: tn.businessLine.ID,
		Email:          "person@example.com",
		FirstName:      "Ivan",
		LastName:       "Petrov",
		MiddleName:     "Ivanovich",
		BirthDate:      birthDate,
	}, now)
	require.NoError(t, err)

	created, err := repository.Create(ctx, c)
	require.NoError(t, err)

	found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.NoError(t, err)
	assert.Equal(t, customer.KindIndividual, found.Kind)
	require.NotNil(t, found.Individual)
	assert.Equal(t, "Ivan", found.Individual.FirstName)
	assert.Equal(t, "Petrov", found.Individual.LastName)
	assert.Equal(t, "Ivanovich", found.Individual.MiddleName)
	assert.Equal(t, birthDate, found.Individual.BirthDate)
	assert.Nil(t, found.Company)
}

func TestRepositoryGetByIDScopedByCompany(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	_, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: uuid.New()})
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestRepositoryCreateRejectsForeignBusinessLine(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	other := seedTenant(t, ctx, pool, "two")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: other.businessLine.ID,
		Name:           "Acme",
		LegalName:      "Acme Ltd",
	}, now)
	require.NoError(t, err)

	_, err = repository.Create(ctx, c)
	require.ErrorIs(t, err, customer.ErrInvalidBusinessLineID)
}

func TestRepositoryCreateRejectsDuplicateEmail(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")

	createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "7700000001")

	duplicate, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "BUYER@example.com", "7700000002", time.Now().UTC()))
	require.ErrorIs(t, err, customer.ErrEmailTaken)
	assert.Nil(t, duplicate)
}

func TestRepositoryAllowsSameEmailAcrossBusinessLines(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	otherLine := seedBusinessLine(t, ctx, pool, tn.company.ID)

	createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "7700000001")

	other, err := repository.Create(ctx, companyCustomerInLine(t, tn.company.ID, otherLine.ID, "buyer@example.com", "7700000002", time.Now().UTC()))
	require.NoError(t, err)
	assert.Equal(t, otherLine.ID, other.BusinessLineID)
}

func TestRepositoryCreateRejectsDuplicateTaxID(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")

	createCompanyCustomer(t, ctx, repository, tn, "a@example.com", "7701234567")

	duplicate, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "b@example.com", "7701234567", time.Now().UTC()))
	require.ErrorIs(t, err, customer.ErrTaxIDTaken)
	assert.Nil(t, duplicate)
}

func TestRepositoryListByBusinessLine(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	otherLine := seedBusinessLine(t, ctx, pool, tn.company.ID)

	older := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	first, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "first@example.com", "7700000001", older))
	require.NoError(t, err)
	second, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "second@example.com", "7700000002", newer))
	require.NoError(t, err)

	other, err := repository.Create(ctx, companyCustomerInLine(t, tn.company.ID, otherLine.ID, "other@example.com", "7700000003", newer))
	require.NoError(t, err)

	list, err := repository.ListByBusinessLine(ctx, tn.company.ID, tn.businessLine.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, second.ID, list[0].ID)
	assert.Equal(t, first.ID, list[1].ID)

	page, err := repository.ListByBusinessLine(ctx, tn.company.ID, tn.businessLine.ID, 1, 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, first.ID, page[0].ID)

	otherList, err := repository.ListByBusinessLine(ctx, tn.company.ID, otherLine.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, otherList, 1)
	assert.Equal(t, other.ID, otherList[0].ID)
}

func TestRepositoryCountByBusinessLine(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	otherLine := seedBusinessLine(t, ctx, pool, tn.company.ID)
	other := seedTenant(t, ctx, pool, "two")

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	_, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "first@example.com", "7700000001", now))
	require.NoError(t, err)
	_, err = repository.Create(ctx, mustCompanyCustomer(t, tn, "second@example.com", "7700000002", now))
	require.NoError(t, err)
	_, err = repository.Create(ctx, companyCustomerInLine(t, tn.company.ID, otherLine.ID, "other@example.com", "7700000003", now))
	require.NoError(t, err)
	_, err = repository.Create(ctx, mustCompanyCustomer(t, other, "foreign@example.com", "7700000004", now))
	require.NoError(t, err)

	count, err := repository.CountByBusinessLine(ctx, tn.company.ID, tn.businessLine.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)

	count, err = repository.CountByBusinessLine(ctx, tn.company.ID, otherLine.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	count, err = repository.CountByBusinessLine(ctx, other.company.ID, tn.businessLine.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
}

func TestRepositoryUpdateState(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	archived, err := repository.UpdateState(ctx, created.ID, tn.company.ID, customer.StateActive, customer.StateArchived, updatedAt)
	require.NoError(t, err)
	assert.Equal(t, customer.StateArchived, archived.State)
	assert.True(t, updatedAt.Equal(archived.UpdatedAt))
	require.NotNil(t, archived.Company)
	assert.Equal(t, "Acme Ltd", archived.Company.LegalName)
	assert.Equal(t, "RU", archived.Company.CountryCode)

	stale, err := repository.UpdateState(ctx, created.ID, tn.company.ID, customer.StateActive, customer.StateArchived, updatedAt)
	require.ErrorIs(t, err, customer.ErrStateConflict)
	assert.Nil(t, stale)

	_, err = repository.UpdateState(ctx, created.ID, uuid.New(), customer.StateArchived, customer.StateActive, updatedAt)
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestRepositoryUpdateCompany(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	updatedAt := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "7701234567")

	updated, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
		CompanyID:          tn.company.ID,
		BusinessLineID:     tn.businessLine.ID,
		Name:               "Acme Updated",
		Email:              "billing@acme.test",
		LegalName:          "Acme Updated Ltd",
		RegistrationNumber: "1234567890",
		CountryCode:        "RU",
	}, updatedAt)
	require.NoError(t, err)
	updated.ID = created.ID

	saved, err := repository.Update(ctx, updated, timePointer(created.UpdatedAt))
	require.NoError(t, err)
	assert.Equal(t, created.ID, saved.ID)
	assert.Equal(t, "Acme Updated", saved.Name)
	assert.Equal(t, "billing@acme.test", saved.Email)
	assert.True(t, updatedAt.Equal(saved.UpdatedAt))
	require.NotNil(t, saved.Company)
	assert.Equal(t, "Acme Updated Ltd", saved.Company.LegalName)
	assert.Equal(t, "RU", saved.Company.CountryCode)

	found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.NoError(t, err)
	assert.Equal(t, "Acme Updated", found.Name)
	require.NotNil(t, found.Company)
	assert.Equal(t, "Acme Updated Ltd", found.Company.LegalName)
}

func TestRepositoryCreateRollsBackBaseRowOnDetailError(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: tn.businessLine.ID,
		Name:           "Acme",
		LegalName:      "Acme Ltd",
	}, now)
	require.NoError(t, err)
	c.Company = nil

	_, err = repository.Create(ctx, c)
	require.ErrorIs(t, err, customer.ErrInvalidKind)

	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM customers WHERE company_id = $1", tn.company.ID).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestRepositoryUpdateRollsBackBaseRowOnDetailError(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	broken := *created
	broken.Name = "Should Not Persist"
	broken.Kind = customer.KindIndividual
	broken.Individual = nil
	broken.UpdatedAt = created.UpdatedAt.Add(time.Hour)

	_, err := repository.Update(ctx, &broken, timePointer(created.UpdatedAt))
	require.ErrorIs(t, err, customer.ErrInvalidKind)

	found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.NoError(t, err)
	assert.Equal(t, created.Name, found.Name)
	assert.True(t, created.UpdatedAt.Equal(found.UpdatedAt))
}

func TestRepositoryUpdateCompanyWithFractionalTimestamp(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	created, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "buyer@example.com", "", now))
	require.NoError(t, err)
	require.Equal(t, 123456000, created.UpdatedAt.Nanosecond())

	updated := *created
	updated.Name = "Acme Updated"
	updated.UpdatedAt = created.UpdatedAt.Add(time.Hour)

	saved, err := repository.Update(ctx, &updated, timePointer(created.UpdatedAt))
	require.NoError(t, err)
	assert.True(t, updated.UpdatedAt.Equal(saved.UpdatedAt))
}

func TestRepositoryUpdateIndividual(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	birthDate := time.Date(1990, 5, 1, 0, 0, 0, 0, time.UTC)

	c, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: tn.businessLine.ID,
		Email:          "person@example.com",
		FirstName:      "Ivan",
		LastName:       "Petrov",
	}, now)
	require.NoError(t, err)
	created, err := repository.Create(ctx, c)
	require.NoError(t, err)

	updated, err := customer.NewIndividualCustomer(customer.CreateIndividualInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: tn.businessLine.ID,
		Email:          "person@example.com",
		FirstName:      "Petr",
		LastName:       "Ivanov",
		MiddleName:     "Petrovich",
		BirthDate:      birthDate,
	}, now)
	require.NoError(t, err)
	updated.ID = created.ID

	saved, err := repository.Update(ctx, updated, timePointer(created.UpdatedAt))
	require.NoError(t, err)
	require.NotNil(t, saved.Individual)
	assert.Equal(t, "Petr", saved.Individual.FirstName)
	assert.Equal(t, "Ivanov", saved.Individual.LastName)
	assert.Equal(t, "Petrovich", saved.Individual.MiddleName)
	assert.Equal(t, birthDate, saved.Individual.BirthDate)
}

func TestRepositoryUpdateRejectsStaleVersion(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	first := *created
	first.Name = "First"
	first.UpdatedAt = created.UpdatedAt.Add(time.Hour)
	saved, err := repository.Update(ctx, &first, timePointer(created.UpdatedAt))
	require.NoError(t, err)

	second := *saved
	second.Name = "Second"
	second.UpdatedAt = saved.UpdatedAt.Add(time.Hour)
	_, err = repository.Update(ctx, &second, timePointer(created.UpdatedAt))
	require.ErrorIs(t, err, customer.ErrUpdateConflict)

	third := *saved
	third.Name = "Third"
	third.UpdatedAt = saved.UpdatedAt.Add(time.Hour)
	savedWithoutExpected, err := repository.Update(ctx, &third, nil)
	require.NoError(t, err)
	assert.Equal(t, "Third", savedWithoutExpected.Name)
	assert.True(t, third.UpdatedAt.Equal(savedWithoutExpected.UpdatedAt))
}

func TestRepositoryUpdateRejectsForeignCompany(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	other := seedTenant(t, ctx, pool, "two")

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	updated := *created
	updated.CompanyID = other.company.ID
	updated.Name = "Acme Updated"

	_, err := repository.Update(ctx, &updated, timePointer(created.UpdatedAt))
	require.ErrorIs(t, err, customer.ErrNotFound)
}

func TestRepositoryUpdateRejectsArchived(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")

	created := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	archiveTime := created.UpdatedAt.Add(time.Hour)
	archived, err := repository.UpdateState(ctx, created.ID, tn.company.ID, customer.StateActive, customer.StateArchived, archiveTime)
	require.NoError(t, err)
	assert.Equal(t, customer.StateArchived, archived.State)

	updated := *created
	updated.Name = "Should Not Apply"
	updated.UpdatedAt = archiveTime.Add(time.Hour)
	_, err = repository.Update(ctx, &updated, timePointer(created.UpdatedAt))
	require.ErrorIs(t, err, customer.ErrArchived)

	found, err := repository.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.NoError(t, err)
	assert.Equal(t, "Acme", found.Name)
	assert.Equal(t, customer.StateArchived, found.State)
}

func TestRepositoryArchivedCustomerDoesNotBlockSameEmailAndTaxID(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	archived := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "7701234567")
	_, err := repository.UpdateState(ctx, archived.ID, tn.company.ID, customer.StateActive, customer.StateArchived, now.Add(time.Hour))
	require.NoError(t, err)

	recreated, err := repository.Create(ctx, mustCompanyCustomer(t, tn, "buyer@example.com", "7701234567", now.Add(2*time.Hour)))
	require.NoError(t, err)
	assert.NotEqual(t, archived.ID, recreated.ID)

	_, err = repository.Create(ctx, mustCompanyCustomer(t, tn, "buyer@example.com", "7709999999", now.Add(3*time.Hour)))
	require.ErrorIs(t, err, customer.ErrEmailTaken)

	_, err = repository.Create(ctx, mustCompanyCustomer(t, tn, "other@example.com", "7701234567", now.Add(3*time.Hour)))
	require.ErrorIs(t, err, customer.ErrTaxIDTaken)
}

func TestRepositoryUnarchiveRejectsTakenEmailAndTaxID(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	emailHolder := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")
	taxHolder := createCompanyCustomer(t, ctx, repository, tn, "holder@example.com", "7701234567")

	_, err := repository.UpdateState(ctx, emailHolder.ID, tn.company.ID, customer.StateActive, customer.StateArchived, now.Add(time.Hour))
	require.NoError(t, err)
	_, err = repository.UpdateState(ctx, taxHolder.ID, tn.company.ID, customer.StateActive, customer.StateArchived, now.Add(time.Hour))
	require.NoError(t, err)

	_, err = repository.Create(ctx, mustCompanyCustomer(t, tn, "buyer@example.com", "", now.Add(2*time.Hour)))
	require.NoError(t, err)
	_, err = repository.Create(ctx, mustCompanyCustomer(t, tn, "other@example.com", "7701234567", now.Add(2*time.Hour)))
	require.NoError(t, err)

	_, err = repository.UpdateState(ctx, emailHolder.ID, tn.company.ID, customer.StateArchived, customer.StateActive, now.Add(3*time.Hour))
	require.ErrorIs(t, err, customer.ErrEmailTaken)

	_, err = repository.UpdateState(ctx, taxHolder.ID, tn.company.ID, customer.StateArchived, customer.StateActive, now.Add(3*time.Hour))
	require.ErrorIs(t, err, customer.ErrTaxIDTaken)
}

func TestRepositoryBankAccountLifecycle(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	account, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		Label:                "Main",
		BankName:             "Sberbank",
		BankIdentifier:       "044525225",
		AccountNumber:        "40817810000000000000",
		CorrespondentAccount: "30101810400000000225",
		CurrencyCode:         "RUB",
	}, now)
	require.NoError(t, err)

	created, err := repository.CreateBankAccount(ctx, tn.company.ID, account)
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, customer.BankAccountStateActive, created.State)
	assert.True(t, now.Equal(created.ValidFrom))

	found, err := repository.GetBankAccountByID(ctx, tn.company.ID, created.ID, customerCreated.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, "Sberbank", found.BankName)

	accounts, err := repository.ListBankAccounts(ctx, tn.company.ID, customerCreated.ID)
	require.NoError(t, err)
	require.Len(t, accounts, 1)

	closedAt := now.Add(24 * time.Hour)
	closed, err := repository.CloseBankAccount(ctx, tn.company.ID, created.ID, customerCreated.ID, closedAt)
	require.NoError(t, err)
	assert.Equal(t, customer.BankAccountStateClosed, closed.State)
	assert.True(t, closedAt.Equal(closed.ValidTo))

	stale, err := repository.CloseBankAccount(ctx, tn.company.ID, created.ID, customerCreated.ID, closedAt)
	require.ErrorIs(t, err, customer.ErrBankAccountStateConflict)
	assert.Nil(t, stale)

	_, err = repository.CloseBankAccount(ctx, tn.company.ID, created.ID, uuid.New(), closedAt)
	require.ErrorIs(t, err, customer.ErrBankAccountNotFound)

	_, err = repository.GetBankAccountByID(ctx, tn.company.ID, uuid.New(), customerCreated.ID)
	require.ErrorIs(t, err, customer.ErrBankAccountNotFound)
}

func TestRepositoryUpdateBankAccount(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)

	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	account, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		Label:                "Main",
		BankName:             "Sberbank",
		BankIdentifier:       "044525225",
		AccountNumber:        "40817810000000000000",
		CorrespondentAccount: "30101810400000000225",
		CurrencyCode:         "RUB",
	}, now)
	require.NoError(t, err)

	created, err := repository.CreateBankAccount(ctx, tn.company.ID, account)
	require.NoError(t, err)

	label := "Updated"
	iban := "ru66 0445 2522 5400 0000 0000"
	updatedAt := created.UpdatedAt.Add(time.Hour)
	before := *created
	require.NoError(t, created.ApplyUpdate(customer.UpdateBankAccountInput{
		Label: &label,
		IBAN:  &iban,
	}, updatedAt))

	expected := before.UpdatedAt
	saved, err := repository.UpdateBankAccount(ctx, tn.company.ID, created, &expected)
	require.NoError(t, err)
	assert.Equal(t, "Updated", saved.Label)
	assert.Equal(t, "RU6604452522540000000000", saved.IBAN)
	assert.Equal(t, "Sberbank", saved.BankName)
	assert.True(t, updatedAt.Equal(saved.UpdatedAt))

	stale := *saved
	stale.Label = "Stale"
	stale.UpdatedAt = saved.UpdatedAt.Add(time.Hour)
	_, err = repository.UpdateBankAccount(ctx, tn.company.ID, &stale, &expected)
	require.ErrorIs(t, err, customer.ErrBankAccountUpdateConflict)

	noExpected := *saved
	noExpected.Label = "No expected"
	noExpected.UpdatedAt = saved.UpdatedAt.Add(time.Hour)
	savedWithoutExpected, err := repository.UpdateBankAccount(ctx, tn.company.ID, &noExpected, nil)
	require.NoError(t, err)
	assert.Equal(t, "No expected", savedWithoutExpected.Label)

	_, err = repository.UpdateBankAccount(ctx, tn.company.ID, &stale, &expected)
	require.ErrorIs(t, err, customer.ErrBankAccountUpdateConflict)

	foreign := *savedWithoutExpected
	foreign.Label = "Foreign"
	foreign.UpdatedAt = savedWithoutExpected.UpdatedAt.Add(time.Hour)
	_, err = repository.UpdateBankAccount(ctx, uuid.New(), &foreign, nil)
	require.ErrorIs(t, err, customer.ErrBankAccountNotFound)

	_, err = repository.UpdateBankAccount(ctx, tn.company.ID, &foreign, nil)
	require.NoError(t, err)

	closedAt := savedWithoutExpected.UpdatedAt.Add(2 * time.Hour)
	_, err = repository.CloseBankAccount(ctx, tn.company.ID, created.ID, customerCreated.ID, closedAt)
	require.NoError(t, err)

	closedUpdate := foreign
	closedUpdate.Label = "Closed update"
	closedUpdate.UpdatedAt = closedAt.Add(time.Hour)
	_, err = repository.UpdateBankAccount(ctx, tn.company.ID, &closedUpdate, nil)
	require.ErrorIs(t, err, customer.ErrInvalidBankAccountState)
}

func TestRepositoryBankAccountsScopedByCompany(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	other := seedTenant(t, ctx, pool, "two")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	account, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)

	_, err = repository.CreateBankAccount(ctx, other.company.ID, account)
	require.ErrorIs(t, err, customer.ErrNotFound)

	created, err := repository.CreateBankAccount(ctx, tn.company.ID, account)
	require.NoError(t, err)

	_, err = repository.GetBankAccountByID(ctx, other.company.ID, created.ID, customerCreated.ID)
	require.ErrorIs(t, err, customer.ErrBankAccountNotFound)

	accounts, err := repository.ListBankAccounts(ctx, other.company.ID, customerCreated.ID)
	require.NoError(t, err)
	assert.Empty(t, accounts)

	_, err = repository.CloseBankAccount(ctx, other.company.ID, created.ID, customerCreated.ID, now.Add(time.Hour))
	require.ErrorIs(t, err, customer.ErrBankAccountNotFound)

	found, err := repository.GetBankAccountByID(ctx, tn.company.ID, created.ID, customerCreated.ID)
	require.NoError(t, err)
	assert.Equal(t, customer.BankAccountStateActive, found.State)
}

func TestRepositoryBankAccountMutationsRejectArchived(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	account, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)
	created, err := repository.CreateBankAccount(ctx, tn.company.ID, account)
	require.NoError(t, err)

	archiveTime := now.Add(time.Hour)
	_, err = repository.UpdateState(ctx, customerCreated.ID, tn.company.ID, customer.StateActive, customer.StateArchived, archiveTime)
	require.NoError(t, err)

	newAccount, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Tinkoff",
		AccountNumber: "40817810000000000001",
		CurrencyCode:  "RUB",
	}, now.Add(2*time.Hour))
	require.NoError(t, err)
	_, err = repository.CreateBankAccount(ctx, tn.company.ID, newAccount)
	require.ErrorIs(t, err, customer.ErrArchived)

	updated := *created
	updated.Label = "Updated"
	updated.UpdatedAt = archiveTime.Add(time.Hour)
	_, err = repository.UpdateBankAccount(ctx, tn.company.ID, &updated, nil)
	require.ErrorIs(t, err, customer.ErrArchived)

	_, err = repository.CloseBankAccount(ctx, tn.company.ID, created.ID, customerCreated.ID, archiveTime.Add(time.Hour))
	require.ErrorIs(t, err, customer.ErrArchived)
}

func TestRepositoryCloseActiveBankAccountsByCustomer(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")
	otherCustomer := createCompanyCustomer(t, ctx, repository, tn, "other@example.com", "")

	first, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)
	firstCreated, err := repository.CreateBankAccount(ctx, tn.company.ID, first)
	require.NoError(t, err)

	second, err := customer.NewBankAccount(customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Tinkoff",
		AccountNumber: "40817810000000000001",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)
	secondCreated, err := repository.CreateBankAccount(ctx, tn.company.ID, second)
	require.NoError(t, err)

	otherAccount, err := customer.NewBankAccount(otherCustomer.ID, customer.CreateBankAccountInput{
		BankName:      "Alpha",
		AccountNumber: "40817810000000000002",
		CurrencyCode:  "RUB",
	}, now)
	require.NoError(t, err)
	otherCreated, err := repository.CreateBankAccount(ctx, tn.company.ID, otherAccount)
	require.NoError(t, err)

	preClosedAt := now.Add(30 * time.Minute)
	_, err = repository.CloseBankAccount(ctx, tn.company.ID, secondCreated.ID, customerCreated.ID, preClosedAt)
	require.NoError(t, err)

	// The guard in SQL: nothing is closed while the customer is still active.
	touched, err := repository.CloseActiveBankAccountsByCustomer(ctx, tn.company.ID, customerCreated.ID, now.Add(45*time.Minute))
	require.NoError(t, err)
	assert.Empty(t, touched)

	archiveTime := now.Add(time.Hour)
	_, err = repository.UpdateState(ctx, customerCreated.ID, tn.company.ID, customer.StateActive, customer.StateArchived, archiveTime)
	require.NoError(t, err)

	closed, err := repository.CloseActiveBankAccountsByCustomer(ctx, tn.company.ID, customerCreated.ID, archiveTime)
	require.NoError(t, err)
	require.Len(t, closed, 1)
	assert.Equal(t, firstCreated.ID, closed[0].ID)
	assert.Equal(t, customer.BankAccountStateClosed, closed[0].State)
	assert.True(t, archiveTime.Equal(closed[0].ValidTo))
	assert.True(t, archiveTime.Equal(closed[0].UpdatedAt))

	again, err := repository.CloseActiveBankAccountsByCustomer(ctx, tn.company.ID, customerCreated.ID, archiveTime.Add(time.Hour))
	require.NoError(t, err)
	assert.Empty(t, again)

	otherFound, err := repository.GetBankAccountByID(ctx, tn.company.ID, otherCreated.ID, otherCustomer.ID)
	require.NoError(t, err)
	assert.Equal(t, customer.BankAccountStateActive, otherFound.State)

	secondFound, err := repository.GetBankAccountByID(ctx, tn.company.ID, secondCreated.ID, customerCreated.ID)
	require.NoError(t, err)
	assert.True(t, preClosedAt.Equal(secondFound.ValidTo))
}
