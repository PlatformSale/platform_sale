package postgres_test

import (
	"context"
	"fmt"
	"net/netip"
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
	"github.com/PlatformSale/platform_sale/internal/session"
	sessionpostgres "github.com/PlatformSale/platform_sale/internal/session/postgres"
	"github.com/PlatformSale/platform_sale/internal/user"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
)

type testRepositories struct {
	companies *companypostgres.Repository
	users     *userpostgres.Repository
	sessions  *sessionpostgres.Repository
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
	schema := fmt.Sprintf("session_test_%d", time.Now().UnixNano())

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
		sessions:  sessionpostgres.NewRepository(pool),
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
		State:     company.StateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return created
}

func createUser(t *testing.T, repository *userpostgres.Repository, companyID uuid.UUID, email string) *user.User {
	t.Helper()

	now := time.Now().UTC()
	created, err := repository.Create(context.Background(), user.User{
		CompanyID: companyID,
		State:     user.StateActive,
		Email:     email,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return created
}

func TestRepositorySessionCompanyScoping(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	other := createCompany(t, repos.companies, "Other", "other.example.com")
	u := createUser(t, repos.users, acme.ID, "user@acme.example.com")

	linkToken := "link-token"
	linkHash := session.HashToken(linkToken)
	pending, err := session.NewPending(acme.ID, u.ID, linkHash, now, session.DefaultLinkTTL, netip.Addr{}, "agent")
	require.NoError(t, err)

	created, err := repos.sessions.CreatePending(ctx, *pending)
	require.NoError(t, err)
	assert.Equal(t, acme.ID, created.CompanyID)
	assert.Equal(t, u.ID, created.UserID)
	assert.Nil(t, created.ActivatedAt)

	_, err = repos.sessions.GetByTokenHash(ctx, other.ID, linkHash)
	require.ErrorIs(t, err, session.ErrNotFound)

	found, err := repos.sessions.GetByTokenHash(ctx, acme.ID, linkHash)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, acme.ID, found.CompanyID)

	sessionHash := session.HashToken("session-token")
	activatedAt := now.Add(time.Minute)
	expiresAt := activatedAt.Add(session.DefaultSessionTTL)

	_, err = repos.sessions.Activate(ctx, other.ID, linkHash, sessionHash, activatedAt, expiresAt)
	require.ErrorIs(t, err, session.ErrNotFound)

	stillPending, err := repos.sessions.GetByTokenHash(ctx, acme.ID, linkHash)
	require.NoError(t, err)
	assert.Nil(t, stillPending.ActivatedAt)

	activated, err := repos.sessions.Activate(ctx, acme.ID, linkHash, sessionHash, activatedAt, expiresAt)
	require.NoError(t, err)
	assert.Equal(t, created.ID, activated.ID)
	assert.Equal(t, acme.ID, activated.CompanyID)
	assert.Equal(t, sessionHash, activated.TokenHash)
	require.NotNil(t, activated.ActivatedAt)

	_, err = repos.sessions.GetByTokenHash(ctx, other.ID, sessionHash)
	require.ErrorIs(t, err, session.ErrNotFound)

	active, err := repos.sessions.GetByTokenHash(ctx, acme.ID, sessionHash)
	require.NoError(t, err)
	assert.Equal(t, created.ID, active.ID)
	assert.Equal(t, acme.ID, active.CompanyID)

	revoked, err := repos.sessions.Revoke(ctx, created.ID, activatedAt.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, acme.ID, revoked.CompanyID)
	require.NotNil(t, revoked.RevokedAt)
}

func TestRepositorySessionCompanyMustMatchUser(t *testing.T) {
	repos := setupRepositories(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	acme := createCompany(t, repos.companies, "Acme", "acme.example.com")
	other := createCompany(t, repos.companies, "Other", "other.example.com")
	u := createUser(t, repos.users, acme.ID, "user@acme.example.com")

	mismatched, err := session.NewPending(other.ID, u.ID, session.HashToken("link-token"), now, session.DefaultLinkTTL, netip.Addr{}, "")
	require.NoError(t, err)

	created, err := repos.sessions.CreatePending(ctx, *mismatched)
	require.Error(t, err)
	assert.Nil(t, created)
}
