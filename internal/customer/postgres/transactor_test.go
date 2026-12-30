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
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/customer"
	customerpostgres "github.com/PlatformSale/platform_sale/internal/customer/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/access"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func setupCustomerTransactor(t *testing.T) (*customerpostgres.Transactor, *pgxpool.Pool) {
	t.Helper()

	pool := setupCustomerPool(t)
	return customerpostgres.NewTransactor(pool), pool
}

func TestCustomerTransactorCreatesAuditInSameTx(t *testing.T) {
	transactor, pool := setupCustomerTransactor(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	actor := audit.UserActor(uuid.New())

	repository := customerpostgres.NewRepository(pool)
	service := customer.NewService(repository, transactor, func() time.Time { return fixedNow })

	created, err := service.CreateCompany(ctx, actor, customer.CreateCompanyInput{
		CompanyID:      tn.company.ID,
		BusinessLineID: tn.businessLine.ID,
		Name:           "Acme",
		LegalName:      "Acme Ltd",
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	require.Equal(t, 1, countAuditEntries(t, ctx, pool, tn.company.ID))
}

func TestCustomerTransactorRollsBackCustomerAndAuditOnError(t *testing.T) {
	transactor, pool := setupCustomerTransactor(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	var created *customer.Customer
	err := transactor.WithinTx(ctx, func(repos customer.Repositories) error {
		c, err := customer.NewCompanyCustomer(customer.CreateCompanyInput{
			CompanyID:      tn.company.ID,
			BusinessLineID: tn.businessLine.ID,
			Name:           "Acme",
			LegalName:      "Acme Ltd",
		}, fixedNow)
		if err != nil {
			return err
		}

		created, err = repos.Customers.Create(ctx, c)
		if err != nil {
			return err
		}

		return customer.ErrEmailTaken
	})
	require.ErrorIs(t, err, customer.ErrEmailTaken)
	require.NotNil(t, created)

	repo := customerpostgres.NewRepository(pool)
	_, err = repo.GetByID(ctx, created.ID, access.Scope{CompanyID: tn.company.ID})
	require.ErrorIs(t, err, customer.ErrNotFound)
	require.Equal(t, 0, countAuditEntries(t, ctx, pool, tn.company.ID))
}

func TestCustomerTransactorAuditsBankAccountMutations(t *testing.T) {
	transactor, pool := setupCustomerTransactor(t)
	ctx := t.Context()
	tn := seedTenant(t, ctx, pool, "one")
	fixedNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	actor := audit.UserActor(uuid.New())

	repository := customerpostgres.NewRepository(pool)
	service := customer.NewService(repository, transactor, func() time.Time { return fixedNow })
	customerCreated := createCompanyCustomer(t, ctx, repository, tn, "buyer@example.com", "")

	account, err := service.CreateBankAccount(ctx, actor, tn.company.ID, customerCreated.ID, customer.CreateBankAccountInput{
		BankName:      "Sberbank",
		AccountNumber: "40817810000000000000",
		CurrencyCode:  "RUB",
	})
	require.NoError(t, err)

	label := "Updated"
	expected := account.UpdatedAt
	_, err = service.UpdateBankAccount(ctx, actor, tn.company.ID, account.ID, customerCreated.ID, customer.UpdateBankAccountInput{
		Label:             &label,
		ExpectedUpdatedAt: &expected,
	})
	require.NoError(t, err)

	_, err = service.CloseBankAccount(ctx, actor, tn.company.ID, account.ID, customerCreated.ID)
	require.NoError(t, err)

	require.Equal(t, 3, countAuditEntries(t, ctx, pool, tn.company.ID))

	var count int
	err = pool.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM audit_logs WHERE company_id = $1 AND root_entity_type = 'customer' AND root_entity_id = $2 AND entity_type = 'bank_account' AND entity_id = $3",
		tn.company.ID,
		customerCreated.ID,
		account.ID,
	).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 3, count)
}

func countAuditEntries(t *testing.T, ctx context.Context, pool *pgxpool.Pool, companyID uuid.UUID) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE company_id = $1", companyID).Scan(&count)
	require.NoError(t, err)
	return count
}

func setupCustomerPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST is not set; skipping postgres integration test")
	}
	cfg, err := config.Load()
	require.NoError(t, err)

	ctx := t.Context()
	baseDSN := cfg.Database.DSN()
	schema := fmt.Sprintf("customer_tx_test_%d", time.Now().UnixNano())

	adminPool, err := platformpostgres.NewPool(ctx, baseDSN)
	require.NoError(t, err)

	quotedSchema := pgx.Identifier{schema}.Sanitize()
	_, err = adminPool.Exec(ctx, "CREATE SCHEMA "+quotedSchema)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), "DROP SCHEMA "+quotedSchema+" CASCADE")
		adminPool.Close()
	})

	testDSN, err := withSearchPathForCustomer(baseDSN, schema)
	require.NoError(t, err)
	require.NoError(t, platformpostgres.Migrate(testDSN))

	pool, err := platformpostgres.NewPool(ctx, testDSN)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return pool
}

func withSearchPathForCustomer(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}

	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()

	return u.String(), nil
}
