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

	"github.com/PlatformSale/platform_sale/internal/audit"
	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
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

type failingAuditRecorder struct {
	err error
}

func (r *failingAuditRecorder) Create(context.Context, *audit.Entry) (*audit.Entry, error) {
	return nil, r.err
}

type failingAuditTransactor struct {
	base registration.Transactor
	err  error
}

func (t *failingAuditTransactor) WithinTx(ctx context.Context, fn func(repos registration.Repositories) error) error {
	return t.base.WithinTx(ctx, func(repos registration.Repositories) error {
		repos.Audit = &failingAuditRecorder{err: t.err}
		return fn(repos)
	})
}

type testEnv struct {
	pool      *pgxpool.Pool
	companies *companypostgres.Repository
	users     *userpostgres.Repository
	audit     *auditpostgres.Repository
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
		audit:     auditpostgres.NewRepository(pool),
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

func newRegistrationService(
	t *testing.T,
	transactor registration.Transactor,
	clock func() time.Time,
) (*registration.Service, *securetoken.Codec) {
	t.Helper()

	tokens, err := securetoken.New([][]byte{testKey}, clock)
	require.NoError(t, err)

	translations, err := i18n.New()
	require.NoError(t, err)

	service, err := registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   "main-domain.com",
		BaseURL:      "https://main-domain.com",
		Now:          clock,
		Translations: translations,
	})
	require.NoError(t, err)

	return service, tokens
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
		if _, auditErr := repos.Audit.Create(ctx, &audit.Entry{
			CompanyID:      created.ID,
			Actor:          audit.SystemActor(),
			RootEntityType: audit.EntityTypeCompany,
			RootEntityID:   created.ID,
			EntityType:     audit.EntityTypeCompany,
			EntityID:       created.ID,
			Action:         audit.ActionCompanyCreated,
			Changes:        audit.Changes(`{"name":[null,"Acme"]}`),
			CreatedAt:      now,
		}); auditErr != nil {
			return auditErr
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

	entries, err := env.audit.List(ctx, createdID, audit.Filter{}, 20, 0)
	require.NoError(t, err)
	assert.Empty(t, entries)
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

	entries, err := env.audit.List(ctx, result.Company.ID, audit.Filter{}, 50, 0)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	entriesByAction := make(map[string]audit.Entry, len(entries))
	for _, entry := range entries {
		entriesByAction[entry.Action] = entry
	}

	createdCompanyEntry, ok := entriesByAction[audit.ActionCompanyCreated]
	require.True(t, ok)
	assert.Equal(t, audit.UserActor(result.User.ID), createdCompanyEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, createdCompanyEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, createdCompanyEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeCompany, createdCompanyEntry.EntityType)
	assert.Equal(t, result.Company.ID, createdCompanyEntry.EntityID)
	assert.JSONEq(t, `{"name":[null,"Acme Ltd"],"domain":[null,"acme.main-domain.com"],"state":[null,"pending"]}`, string(createdCompanyEntry.Changes))

	createdUserEntry, ok := entriesByAction[audit.ActionUserCreated]
	require.True(t, ok)
	assert.Equal(t, audit.UserActor(result.User.ID), createdUserEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, createdUserEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, createdUserEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeUser, createdUserEntry.EntityType)
	assert.Equal(t, result.User.ID, createdUserEntry.EntityID)
	assert.JSONEq(t, `{"email":[null,"owner@example.com"],"state":[null,"pending"]}`, string(createdUserEntry.Changes))

	createdLineEntry, ok := entriesByAction[audit.ActionBusinessLineCreated]
	require.True(t, ok)
	assert.Equal(t, audit.UserActor(result.User.ID), createdLineEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, createdLineEntry.RootEntityType)
	assert.Equal(t, result.Company.ID, createdLineEntry.RootEntityID)
	assert.Equal(t, audit.EntityTypeBusinessLine, createdLineEntry.EntityType)
	assert.Equal(t, defaultLine.ID, createdLineEntry.EntityID)
	assert.JSONEq(t, `{"name":[null,"Main business"],"state":[null,"active"]}`, string(createdLineEntry.Changes))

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

	entries, err = env.audit.List(ctx, result.Company.ID, audit.Filter{}, 50, 0)
	require.NoError(t, err)
	require.Len(t, entries, 5)
	entriesByAction = make(map[string]audit.Entry, len(entries))
	for _, entry := range entries {
		entriesByAction[entry.Action] = entry
	}

	companyStateEntry, ok := entriesByAction[audit.ActionCompanyStateChanged]
	require.True(t, ok)
	assert.Equal(t, audit.UserActor(result.User.ID), companyStateEntry.Actor)
	assert.Equal(t, audit.EntityTypeCompany, companyStateEntry.EntityType)
	assert.Equal(t, result.Company.ID, companyStateEntry.EntityID)
	assert.JSONEq(t, `{"state":["pending","active"]}`, string(companyStateEntry.Changes))

	userStateEntry, ok := entriesByAction[audit.ActionUserStateChanged]
	require.True(t, ok)
	assert.Equal(t, audit.UserActor(result.User.ID), userStateEntry.Actor)
	assert.Equal(t, audit.EntityTypeUser, userStateEntry.EntityType)
	assert.Equal(t, result.User.ID, userStateEntry.EntityID)
	assert.JSONEq(t, `{"state":["pending","active"]}`, string(userStateEntry.Changes))

	again, err := service.Confirm(ctx, confirmToken)
	require.NoError(t, err)
	assert.True(t, again.AlreadyConfirmed)

	entries, err = env.audit.List(ctx, result.Company.ID, audit.Filter{}, 50, 0)
	require.NoError(t, err)
	assert.Len(t, entries, 5)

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

func TestServiceRegisterRollsBackOnAuditError(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	riverClient := newRiverClient(t, env.pool, newFakeSender())
	baseTransactor := registrationpostgres.NewTransactor(env.pool, riverClient)
	auditErr := errors.New("audit unavailable")
	service, _ := newRegistrationService(t, &failingAuditTransactor{base: baseTransactor, err: auditErr}, clock)

	result, err := service.Register(ctx, registration.RegisterInput{
		CompanyName: "Acme Ltd",
		Subdomain:   "acme",
		Email:       "owner@example.com",
	})
	require.ErrorIs(t, err, auditErr)
	assert.Nil(t, result)

	var companiesCount, usersCount, businessLinesCount, auditCount, jobsCount int
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM companies),
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM business_lines),
			(SELECT count(*) FROM audit_logs),
			(SELECT count(*) FROM river_job)
	`).Scan(&companiesCount, &usersCount, &businessLinesCount, &auditCount, &jobsCount))
	assert.Zero(t, companiesCount)
	assert.Zero(t, usersCount)
	assert.Zero(t, businessLinesCount)
	assert.Zero(t, auditCount)
	assert.Zero(t, jobsCount)
}

func TestServiceConfirmRollsBackOnAuditError(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	companyRecord, err := env.companies.Create(ctx, company.Company{
		Name:      "Acme",
		Domain:    "acme.main-domain.com",
		State:     company.StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)
	userRecord, err := env.users.Create(ctx, user.User{
		CompanyID: companyRecord.ID,
		Email:     "owner@example.com",
		State:     user.StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	riverClient := newRiverClient(t, env.pool, newFakeSender())
	baseTransactor := registrationpostgres.NewTransactor(env.pool, riverClient)
	auditErr := errors.New("audit unavailable")
	service, tokens := newRegistrationService(t, &failingAuditTransactor{base: baseTransactor, err: auditErr}, clock)

	token, err := tokens.Sign(securetoken.Claims{
		Purpose:   registration.ConfirmTokenPurpose,
		CompanyID: companyRecord.ID,
		UserID:    userRecord.ID,
		ExpiresAt: now.Add(time.Hour),
	})
	require.NoError(t, err)

	result, err := service.Confirm(ctx, token)
	require.ErrorIs(t, err, auditErr)
	assert.Nil(t, result)

	gotCompany, err := env.companies.GetByID(ctx, companyRecord.ID)
	require.NoError(t, err)
	assert.Equal(t, company.StatePending, gotCompany.State)

	gotUser, err := env.users.GetByID(ctx, userRecord.ID)
	require.NoError(t, err)
	assert.Equal(t, user.StatePending, gotUser.State)

	entries, err := env.audit.List(ctx, companyRecord.ID, audit.Filter{}, 20, 0)
	require.NoError(t, err)
	assert.Empty(t, entries)

	var jobsCount int
	require.NoError(t, env.pool.QueryRow(ctx, "SELECT count(*) FROM river_job").Scan(&jobsCount))
	assert.Zero(t, jobsCount)
}
