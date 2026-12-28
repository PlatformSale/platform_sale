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
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/audit"
	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	platformpostgres "github.com/PlatformSale/platform_sale/internal/platform/postgres"
)

func setupRepository(t *testing.T) (*auditpostgres.Repository, *pgxpool.Pool) {
	t.Helper()

	pool := setupPool(t)
	return auditpostgres.NewRepository(pool), pool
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
	schema := fmt.Sprintf("audit_test_%d", time.Now().UnixNano())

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

func seedCompany(t *testing.T, ctx context.Context, pool *pgxpool.Pool, suffix string) company.Company {
	t.Helper()

	companies := companypostgres.NewRepository(pool)
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

	created, err := companies.Create(ctx, company.Company{
		Name:      "Acme " + suffix,
		Domain:    "acme-" + suffix + ".example.com",
		State:     company.StateActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return *created
}

func insertRawEntry(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	id, companyID uuid.UUID,
	actorType string,
	actorID any,
	rootEntityType string,
	rootEntityID uuid.UUID,
	entityType string,
	entityID uuid.UUID,
	action string,
	changes string,
	createdAt time.Time,
) {
	t.Helper()

	_, err := pool.Exec(ctx, `
		INSERT INTO audit_logs (id, company_id, actor_type, actor_id, root_entity_type, root_entity_id, entity_type, entity_id, action, changes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11)`,
		id, companyID, actorType, actorID, rootEntityType, rootEntityID, entityType, entityID, action, changes, createdAt,
	)
	require.NoError(t, err)
}

func TestRepositoryCreateAndRoundTrip(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	acme := seedCompany(t, ctx, pool, "one")
	createdAt := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	userID := uuid.New()
	rootID := uuid.New()
	entityID := uuid.New()

	created, err := repository.Create(ctx, &audit.Entry{
		CompanyID:      acme.ID,
		Actor:          audit.UserActor(userID),
		RootEntityType: "customer",
		RootEntityID:   rootID,
		EntityType:     "customer",
		EntityID:       entityID,
		Action:         "customer.updated",
		Changes:        audit.Changes(`{"name":["Acme","Acme LLC"]}`),
		CreatedAt:      createdAt,
	})
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, acme.ID, created.CompanyID)
	assert.Equal(t, audit.UserActor(userID), created.Actor)
	assert.Equal(t, "customer", created.RootEntityType)
	assert.Equal(t, rootID, created.RootEntityID)
	assert.Equal(t, "customer", created.EntityType)
	assert.Equal(t, entityID, created.EntityID)
	assert.Equal(t, "customer.updated", created.Action)
	assert.JSONEq(t, `{"name":["Acme","Acme LLC"]}`, string(created.Changes))
	assert.True(t, createdAt.Equal(created.CreatedAt))

	system, err := repository.Create(ctx, &audit.Entry{
		CompanyID:      acme.ID,
		Actor:          audit.SystemActor(),
		RootEntityType: "customer",
		RootEntityID:   rootID,
		EntityType:     "customer",
		EntityID:       entityID,
		Action:         "customer.created",
		CreatedAt:      createdAt,
	})
	require.NoError(t, err)
	assert.Equal(t, audit.SystemActor(), system.Actor)
	assert.JSONEq(t, `{}`, string(system.Changes))

	var actorID pgtype.Text
	err = pool.QueryRow(ctx, "SELECT actor_id FROM audit_logs WHERE id = $1", system.ID).Scan(&actorID)
	require.NoError(t, err)
	assert.False(t, actorID.Valid)

	entries, err := repository.List(ctx, acme.ID, audit.Filter{}, 10, 0)
	require.NoError(t, err)
	require.Len(t, entries, 2)

	var foundSystem bool
	for _, entry := range entries {
		if entry.ID == system.ID {
			foundSystem = true
			assert.Equal(t, audit.SystemActor(), entry.Actor)
			assert.JSONEq(t, `{}`, string(entry.Changes))
		}
	}
	assert.True(t, foundSystem)
}

func TestRepositoryCreateRejectsInvalidEntry(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	acme := seedCompany(t, ctx, pool, "one")

	_, err := repository.Create(ctx, nil)
	require.Error(t, err)

	_, err = repository.Create(ctx, &audit.Entry{
		CompanyID:      acme.ID,
		Actor:          audit.Actor{Type: "robot", ID: "1"},
		RootEntityType: "customer",
		RootEntityID:   uuid.New(),
		EntityType:     "customer",
		EntityID:       uuid.New(),
		Action:         "customer.created",
		CreatedAt:      time.Now().UTC(),
	})
	require.ErrorIs(t, err, audit.ErrInvalidActor)
}

func TestRepositoryListOrderingAndPagination(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	acme := seedCompany(t, ctx, pool, "one")

	older := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

	idLow := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	idHigh := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	idOld := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	rootID := uuid.New()

	insertRawEntry(t, ctx, pool, idOld, acme.ID, "system", nil, "customer", rootID, "customer", rootID, "customer.created", `{}`, older)
	insertRawEntry(t, ctx, pool, idLow, acme.ID, "system", nil, "customer", rootID, "customer", rootID, "customer.updated", `{}`, newer)
	insertRawEntry(t, ctx, pool, idHigh, acme.ID, "system", nil, "customer", rootID, "customer", rootID, "customer.updated", `{}`, newer)

	entries, err := repository.List(ctx, acme.ID, audit.Filter{}, 10, 0)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.Equal(t, idLow, entries[0].ID)
	assert.Equal(t, idHigh, entries[1].ID)
	assert.Equal(t, idOld, entries[2].ID)

	page, err := repository.List(ctx, acme.ID, audit.Filter{}, 2, 0)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, idLow, page[0].ID)
	assert.Equal(t, idHigh, page[1].ID)

	page, err = repository.List(ctx, acme.ID, audit.Filter{}, 1, 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, idHigh, page[0].ID)

	page, err = repository.List(ctx, acme.ID, audit.Filter{}, 1, 2)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, idOld, page[0].ID)

	count, err := repository.Count(ctx, acme.ID, audit.Filter{})
	require.NoError(t, err)
	assert.Equal(t, int64(3), count)

	_, err = repository.List(ctx, acme.ID, audit.Filter{}, 0, 0)
	require.ErrorIs(t, err, audit.ErrInvalidPagination)

	_, err = repository.List(ctx, acme.ID, audit.Filter{}, 10, -1)
	require.ErrorIs(t, err, audit.ErrInvalidPagination)
}

func TestRepositoryFiltersAndCompanyIsolation(t *testing.T) {
	repository, pool := setupRepository(t)
	ctx := t.Context()
	acme := seedCompany(t, ctx, pool, "one")
	other := seedCompany(t, ctx, pool, "two")

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	customerA := uuid.New()
	customerB := uuid.New()
	bankAccountA := uuid.New()

	idRootA := uuid.MustParse("00000000-0000-0000-0000-000000000011")
	idBankA := uuid.MustParse("00000000-0000-0000-0000-000000000012")
	idRootB := uuid.MustParse("00000000-0000-0000-0000-000000000013")
	idForeign := uuid.MustParse("00000000-0000-0000-0000-000000000014")

	insertRawEntry(t, ctx, pool, idRootA, acme.ID, "system", nil, "customer", customerA, "customer", customerA, "customer.created", `{}`, now)
	insertRawEntry(t, ctx, pool, idBankA, acme.ID, "system", nil, "customer", customerA, "bank_account", bankAccountA, "bank_account.created", `{}`, now.Add(time.Second))
	insertRawEntry(t, ctx, pool, idRootB, acme.ID, "system", nil, "customer", customerB, "customer", customerB, "customer.created", `{}`, now.Add(2*time.Second))
	insertRawEntry(t, ctx, pool, idForeign, other.ID, "system", nil, "customer", customerA, "customer", customerA, "customer.created", `{}`, now.Add(3*time.Second))

	rootFilter := audit.Filter{Root: &audit.EntityRef{Type: "customer", ID: customerA}}
	entityFilter := audit.Filter{Entity: &audit.EntityRef{Type: "bank_account", ID: bankAccountA}}
	bothFilter := audit.Filter{
		Root:   &audit.EntityRef{Type: "customer", ID: customerA},
		Entity: &audit.EntityRef{Type: "bank_account", ID: bankAccountA},
	}

	cases := []struct {
		name      string
		companyID uuid.UUID
		filter    audit.Filter
		wantIDs   []uuid.UUID
		wantCount int64
	}{
		{name: "none", companyID: acme.ID, filter: audit.Filter{}, wantIDs: []uuid.UUID{idRootB, idBankA, idRootA}, wantCount: 3},
		{name: "root", companyID: acme.ID, filter: rootFilter, wantIDs: []uuid.UUID{idBankA, idRootA}, wantCount: 2},
		{name: "entity", companyID: acme.ID, filter: entityFilter, wantIDs: []uuid.UUID{idBankA}, wantCount: 1},
		{name: "both", companyID: acme.ID, filter: bothFilter, wantIDs: []uuid.UUID{idBankA}, wantCount: 1},
		{name: "other company", companyID: other.ID, filter: audit.Filter{}, wantIDs: []uuid.UUID{idForeign}, wantCount: 1},
		{name: "other company root", companyID: other.ID, filter: rootFilter, wantIDs: []uuid.UUID{idForeign}, wantCount: 1},
		{name: "other company entity", companyID: other.ID, filter: entityFilter, wantIDs: []uuid.UUID{}, wantCount: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := repository.List(ctx, tc.companyID, tc.filter, 10, 0)
			require.NoError(t, err)
			assert.Equal(t, tc.wantIDs, entryIDs(entries))

			count, err := repository.Count(ctx, tc.companyID, tc.filter)
			require.NoError(t, err)
			assert.Equal(t, tc.wantCount, count)
		})
	}

	invalidFilters := []audit.Filter{
		{Root: &audit.EntityRef{Type: "", ID: uuid.New()}},
		{Root: &audit.EntityRef{Type: "customer", ID: uuid.Nil}},
		{Entity: &audit.EntityRef{Type: "", ID: uuid.New()}},
		{Entity: &audit.EntityRef{Type: "customer", ID: uuid.Nil}},
	}
	for _, filter := range invalidFilters {
		_, err := repository.List(ctx, acme.ID, filter, 10, 0)
		require.ErrorIs(t, err, audit.ErrInvalidFilter)

		_, err = repository.Count(ctx, acme.ID, filter)
		require.ErrorIs(t, err, audit.ErrInvalidFilter)
	}
}

func entryIDs(entries []audit.Entry) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}

	return ids
}
