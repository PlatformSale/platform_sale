package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/registration/jobs"
	registrationpostgres "github.com/PlatformSale/platform_sale/internal/registration/postgres"
	"github.com/PlatformSale/platform_sale/internal/user"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

type testEnv struct {
	pool      *pgxpool.Pool
	companies *companypostgres.Repository
	users     *userpostgres.Repository
}

func setupTestEnv(t *testing.T) testEnv {
	t.Helper()

	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST is not set; skipping postgres integration test")
	}

	cfg, err := config.Load()
	require.NoError(t, err)

	ctx := context.Background()
	baseDSN := cfg.Database.DSN()
	schema := fmt.Sprintf("registration_test_%d", time.Now().UnixNano())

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

	return testEnv{
		pool:      pool,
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

type fakeSender struct {
	sent chan string
}

func newFakeSender() *fakeSender {
	return &fakeSender{sent: make(chan string, 4)}
}

func (f *fakeSender) SendConfirmation(_ context.Context, _, _, confirmURL string) error {
	f.sent <- confirmURL
	return nil
}

func newRiverClient(t *testing.T, pool *pgxpool.Pool, sender registration.EmailSender) *river.Client[pgx.Tx] {
	t.Helper()

	workers := river.NewWorkers()
	river.AddWorker(workers, jobs.NewConfirmationEmailWorker(sender))

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 1},
		},
		Workers: workers,
	})
	require.NoError(t, err)

	return client
}

func TestTransactorRollsBackOnError(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	now := time.Now().UTC()
	rollbackErr := errors.New("rollback")
	transactor := registrationpostgres.NewTransactor(env.pool, newRiverClient(t, env.pool, newFakeSender()))

	var createdID uuid.UUID
	err := transactor.WithinTx(ctx, func(repos registration.Repositories) error {
		created, createErr := repos.Companies.Create(ctx, company.Company{
			Name:      "Acme",
			Domain:    "acme.main-domain.com",
			State:     company.StatePending,
			CreatedAt: now,
			UpdatedAt: now,
		})
		if createErr != nil {
			return createErr
		}
		if enqueueErr := repos.Jobs.EnqueueConfirmation(ctx, registration.ConfirmationJob{
			CompanyID:   created.ID,
			UserID:      uuid.New(),
			To:          "owner@example.com",
			CompanyName: created.Name,
			ConfirmURL:  "https://main-domain.com/join/confirm?token=test",
		}); enqueueErr != nil {
			return enqueueErr
		}
		createdID = created.ID
		return rollbackErr
	})
	require.ErrorIs(t, err, rollbackErr)

	_, err = env.companies.GetByID(ctx, createdID)
	require.ErrorIs(t, err, company.ErrNotFound)

	var jobsCount int
	require.NoError(t, env.pool.QueryRow(ctx, "SELECT count(*) FROM river_job").Scan(&jobsCount))
	assert.Equal(t, 0, jobsCount)
}

func TestServiceRegisterAndConfirm(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	tokens, err := securetoken.New([][]byte{testKey}, clock)
	require.NoError(t, err)
	sender := newFakeSender()
	riverClient := newRiverClient(t, env.pool, sender)
	require.NoError(t, riverClient.Start(context.Background()))
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		require.NoError(t, riverClient.Stop(stopCtx))
	})
	transactor := registrationpostgres.NewTransactor(env.pool, riverClient)

	translations, err := i18n.New()
	require.NoError(t, err)

	service, err := registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   "main-domain.com",
		BaseURL:      "https://main-domain.com",
		Now:          clock,
		Translations: translations,
	})
	require.NoError(t, err)

	result, err := service.Register(ctx, registration.RegisterInput{
		CompanyName: "Acme Ltd",
		Subdomain:   "acme",
		Email:       "Owner@Example.COM",
	})
	require.NoError(t, err)

	companyRecord, err := env.companies.GetByID(ctx, result.Company.ID)
	require.NoError(t, err)
	assert.Equal(t, company.StatePending, companyRecord.State)
	assert.Equal(t, "acme.main-domain.com", companyRecord.Domain)

	defaultLine, err := env.companies.GetDefaultBusinessLine(ctx, result.Company.ID)
	require.NoError(t, err)
	assert.Equal(t, result.Company.ID, defaultLine.CompanyID)
	assert.Equal(t, "Main business", defaultLine.Name)
	assert.Equal(t, company.BusinessLineStateActive, defaultLine.State)

	userRecord, err := env.users.GetByID(ctx, result.User.ID)
	require.NoError(t, err)
	assert.Equal(t, user.StatePending, userRecord.State)
	assert.Equal(t, "owner@example.com", userRecord.Email)

	var confirmURL string
	select {
	case confirmURL = <-sender.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("confirmation email job was not worked")
	}
	parsed, err := url.Parse(confirmURL)
	require.NoError(t, err)
	confirmToken := parsed.Query().Get("token")
	require.NotEmpty(t, confirmToken)

	confirmed, err := service.Confirm(ctx, confirmToken)
	require.NoError(t, err)
	assert.False(t, confirmed.AlreadyConfirmed)

	companyRecord, err = env.companies.GetByID(ctx, result.Company.ID)
	require.NoError(t, err)
	assert.Equal(t, company.StateActive, companyRecord.State)

	userRecord, err = env.users.GetByID(ctx, result.User.ID)
	require.NoError(t, err)
	assert.Equal(t, user.StateActive, userRecord.State)

	again, err := service.Confirm(ctx, confirmToken)
	require.NoError(t, err)
	assert.True(t, again.AlreadyConfirmed)

	require.NoError(t, companyRecord.Transition(company.StateInactive))
	_, err = env.companies.UpdateState(ctx, companyRecord.ID, company.StateActive, company.StateInactive, now)
	require.NoError(t, err)
	require.NoError(t, userRecord.Transition(user.StateInactive))
	_, err = env.users.UpdateState(ctx, userRecord.ID, user.StateActive, user.StateInactive, now)
	require.NoError(t, err)

	replay, err := service.Confirm(ctx, confirmToken)
	require.ErrorIs(t, err, registration.ErrInvalidToken)
	assert.Nil(t, replay)
}
