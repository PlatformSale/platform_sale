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

	"github.com/PlatformSale/platform_sale/internal/apikey"
	apikeypostgres "github.com/PlatformSale/platform_sale/internal/apikey/postgres"
	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
	"github.com/PlatformSale/platform_sale/internal/user"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
)

type tenant struct {
	company company.Company
	user    user.User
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
	schema := fmt.Sprintf("apikey_test_%d", time.Now().UnixNano())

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

func seedTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, suffix string) tenant {
	t.Helper()

	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	companies := companypostgres.NewRepository(pool)
	c, err := companies.Create(ctx, company.Company{
		Name:      "Acme " + suffix,
		Domain:    "acme-" + suffix + ".example.com",
		State:     company.StateInactive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	users := userpostgres.NewRepository(pool)
	u, err := users.Create(ctx, user.User{
		CompanyID: c.ID,
		Email:     "user-" + suffix + "@example.com",
		State:     user.StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return tenant{company: *c, user: *u}
}

func newStoredKey(tn tenant, keyID string, now time.Time) *apikey.Key {
	return &apikey.Key{
		CompanyID:       tn.company.ID,
		Name:            "Integration key",
		KeyID:           keyID,
		SecretHash:      apikey.HashToken("ps_live_" + keyID + "_secret"),
		Scopes:          []string{apikey.ScopeCustomersRead},
		CreatedByUserID: tn.user.ID,
		CreatedAt:       now,
	}
}

func TestRepositoryCreateWithBusinessLine(t *testing.T) {
	pool := setupPool(t)
	ctx := t.Context()
	repo := apikeypostgres.NewRepository(pool)
	tn := seedTenant(t, ctx, pool, "line")
	other := seedTenant(t, ctx, pool, "other")
	createdAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	now := createdAt

	companies := companypostgres.NewRepository(pool)
	ownLine, err := companies.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: tn.company.ID,
		Name:      "Retail",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)
	otherLine, err := companies.CreateBusinessLine(ctx, company.BusinessLine{
		CompanyID: other.company.ID,
		Name:      "Wholesale",
		State:     company.BusinessLineStateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	ownKey := newStoredKey(tn, "0123456789abcdef", createdAt)
	ownKey.BusinessLineID = &ownLine.ID
	created, err := repo.Create(ctx, ownKey)
	require.NoError(t, err)
	require.NotNil(t, created.BusinessLineID)
	assert.Equal(t, ownLine.ID, *created.BusinessLineID)

	found, err := repo.GetByIDAndCompany(ctx, created.ID, tn.company.ID)
	require.NoError(t, err)
	require.NotNil(t, found.BusinessLineID)
	assert.Equal(t, ownLine.ID, *found.BusinessLineID)

	foreignKey := newStoredKey(tn, "fedcba9876543210", createdAt.Add(time.Hour))
	foreignKey.BusinessLineID = &otherLine.ID
	_, err = repo.Create(ctx, foreignKey)
	require.ErrorIs(t, err, apikey.ErrInvalidBusinessLineID)
}

func TestRepositoryCreateGetListAndRevoke(t *testing.T) {
	pool := setupPool(t)
	ctx := t.Context()
	repo := apikeypostgres.NewRepository(pool)
	tn := seedTenant(t, ctx, pool, "one")
	other := seedTenant(t, ctx, pool, "two")
	createdAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	token, err := apikey.GenerateToken()
	require.NoError(t, err)
	created, err := repo.Create(ctx, &apikey.Key{
		CompanyID:       tn.company.ID,
		Name:            "CI key",
		KeyID:           token.KeyID,
		SecretHash:      token.Hash,
		Scopes:          []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite},
		CreatedByUserID: tn.user.ID,
		CreatedAt:       createdAt,
	})
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, token.KeyID, created.KeyID)
	assert.Equal(t, []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}, created.Scopes)
	assert.Nil(t, created.ExpiresAt)
	assert.Nil(t, created.RevokedAt)
	assert.Nil(t, created.LastUsedAt)

	foundByID, err := repo.GetByIDAndCompany(ctx, created.ID, tn.company.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByID.ID)
	assert.Equal(t, token.Hash, foundByID.SecretHash)

	foundByKeyID, err := repo.GetByKeyIDAndCompany(ctx, token.KeyID, tn.company.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, foundByKeyID.ID)

	_, err = repo.GetByIDAndCompany(ctx, created.ID, other.company.ID)
	require.ErrorIs(t, err, apikey.ErrNotFound)
	_, err = repo.GetByKeyIDAndCompany(ctx, token.KeyID, other.company.ID)
	require.ErrorIs(t, err, apikey.ErrNotFound)
	_, err = repo.GetByKeyIDAndCompany(ctx, "missing", tn.company.ID)
	require.ErrorIs(t, err, apikey.ErrNotFound)

	second, err := repo.Create(ctx, newStoredKey(tn, "0123456789abcdef", createdAt.Add(time.Hour)))
	require.NoError(t, err)

	keys, err := repo.ListByCompany(ctx, tn.company.ID)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Equal(t, second.ID, keys[0].ID)
	assert.Equal(t, created.ID, keys[1].ID)

	names, err := repo.ListNamesByCompanyAndIDs(ctx, tn.company.ID, []uuid.UUID{created.ID, second.ID})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]string{
		created.ID: "CI key",
		second.ID:  "Integration key",
	}, names)

	names, err = repo.ListNamesByCompanyAndIDs(ctx, other.company.ID, []uuid.UUID{created.ID})
	require.NoError(t, err)
	assert.Empty(t, names)

	_, err = repo.Create(ctx, newStoredKey(tn, token.KeyID, createdAt))
	require.ErrorIs(t, err, apikey.ErrKeyIDTaken)

	lastUsedAt := createdAt.Add(2 * time.Hour)
	require.NoError(t, repo.UpdateLastUsed(ctx, created.ID, lastUsedAt))
	updated, err := repo.GetByIDAndCompany(ctx, created.ID, tn.company.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.LastUsedAt)
	assert.True(t, lastUsedAt.Equal(*updated.LastUsedAt))

	revokedAt := createdAt.Add(3 * time.Hour)
	revoked, err := repo.Revoke(ctx, created.ID, tn.company.ID, revokedAt)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	assert.True(t, revokedAt.Equal(*revoked.RevokedAt))

	_, err = repo.Revoke(ctx, created.ID, tn.company.ID, revokedAt.Add(time.Hour))
	require.ErrorIs(t, err, apikey.ErrNotFound)

	_, err = repo.Revoke(ctx, second.ID, other.company.ID, revokedAt)
	require.ErrorIs(t, err, apikey.ErrNotFound)
}

func TestServiceCreateAndRevokeRecordAuditInTransaction(t *testing.T) {
	pool := setupPool(t)
	ctx := t.Context()
	repo := apikeypostgres.NewRepository(pool)
	transactor := apikeypostgres.NewTransactor(pool)
	tn := seedTenant(t, ctx, pool, "one")
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	actor := audit.UserActor(tn.user.ID)

	service, err := apikey.NewService(repo, transactor, apikey.Config{Now: func() time.Time { return now }})
	require.NoError(t, err)

	expiresAt := now.Add(24 * time.Hour)
	created, err := service.Create(ctx, actor, tn.company.ID, apikey.CreateInput{
		Name:      "CI key",
		Scopes:    []string{apikey.ScopeCustomersRead},
		ExpiresAt: &expiresAt,
	})
	require.NoError(t, err)
	require.NotNil(t, created.Key)
	assert.Equal(t, created.Key.ID, created.Key.ID)
	keyID, _, ok := apikey.ParseToken(created.Secret)
	require.True(t, ok)
	assert.Equal(t, created.Key.KeyID, keyID)

	stored, err := repo.GetByIDAndCompany(ctx, created.Key.ID, tn.company.ID)
	require.NoError(t, err)
	assert.Equal(t, apikey.HashToken(created.Secret), stored.SecretHash)
	assert.NotEqual(t, created.Secret, string(stored.SecretHash))

	var count int
	require.NoError(t, pool.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM audit_logs WHERE company_id = $1 AND root_entity_type = 'api_key' AND entity_type = 'api_key' AND entity_id = $2 AND action = $3",
		tn.company.ID,
		created.Key.ID,
		audit.ActionAPIKeyCreated,
	).Scan(&count))
	assert.Equal(t, 1, count)

	revoked, err := service.Revoke(ctx, actor, tn.company.ID, created.Key.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	assert.True(t, now.Equal(*revoked.RevokedAt))

	require.NoError(t, pool.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM audit_logs WHERE company_id = $1 AND root_entity_type = 'api_key' AND action = $2",
		tn.company.ID,
		audit.ActionAPIKeyRevoked,
	).Scan(&count))
	assert.Equal(t, 1, count)

	again, err := service.Revoke(ctx, actor, tn.company.ID, created.Key.ID)
	require.NoError(t, err)
	assert.True(t, revoked.RevokedAt.Equal(*again.RevokedAt))

	require.NoError(t, pool.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM audit_logs WHERE company_id = $1 AND root_entity_type = 'api_key' AND action = $2",
		tn.company.ID,
		audit.ActionAPIKeyRevoked,
	).Scan(&count))
	assert.Equal(t, 1, count)
}
