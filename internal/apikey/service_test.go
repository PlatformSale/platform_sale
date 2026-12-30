package apikey_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/audit"
)

var serviceNow = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

type fakeRepository struct {
	keys map[uuid.UUID]*apikey.Key

	createCalls       int
	createCollisions  int
	createErr         error
	getErr            error
	listKeys          []apikey.Key
	listErr           error
	revokeErr         error
	updateLastUsedErr error

	updateLastUsedCalls int
	lastUpdateID        uuid.UUID
	lastUpdateTime      time.Time
}

func newFakeRepository(keys ...apikey.Key) *fakeRepository {
	repo := &fakeRepository{keys: make(map[uuid.UUID]*apikey.Key, len(keys))}
	for i := range keys {
		key := cloneKey(keys[i])
		repo.keys[key.ID] = &key
	}

	return repo
}

func (r *fakeRepository) Create(_ context.Context, k *apikey.Key) (*apikey.Key, error) {
	r.createCalls++
	if r.createErr != nil {
		return nil, r.createErr
	}
	if r.createCollisions > 0 {
		r.createCollisions--
		return nil, apikey.ErrKeyIDTaken
	}

	stored := cloneKey(*k)
	if stored.ID == uuid.Nil {
		stored.ID = uuid.New()
	}
	for _, existing := range r.keys {
		if existing.KeyID == stored.KeyID {
			return nil, apikey.ErrKeyIDTaken
		}
	}
	r.keys[stored.ID] = &stored

	result := cloneKey(stored)
	return &result, nil
}

func (r *fakeRepository) GetByIDAndCompany(_ context.Context, id, companyID uuid.UUID) (*apikey.Key, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}

	key, ok := r.keys[id]
	if !ok || key.CompanyID != companyID {
		return nil, apikey.ErrNotFound
	}

	result := cloneKey(*key)
	return &result, nil
}

func (r *fakeRepository) GetByKeyIDAndCompany(_ context.Context, keyID string, companyID uuid.UUID) (*apikey.Key, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}

	for _, key := range r.keys {
		if key.KeyID == keyID && key.CompanyID == companyID {
			result := cloneKey(*key)
			return &result, nil
		}
	}

	return nil, apikey.ErrNotFound
}

func (r *fakeRepository) ListByCompany(_ context.Context, _ uuid.UUID) ([]apikey.Key, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}

	return r.listKeys, nil
}

func (r *fakeRepository) Revoke(_ context.Context, id, companyID uuid.UUID, now time.Time) (*apikey.Key, error) {
	if r.revokeErr != nil {
		return nil, r.revokeErr
	}

	key, ok := r.keys[id]
	if !ok || key.CompanyID != companyID || key.RevokedAt != nil {
		return nil, apikey.ErrNotFound
	}

	revokedAt := now
	key.RevokedAt = &revokedAt
	result := cloneKey(*key)
	return &result, nil
}

func (r *fakeRepository) UpdateLastUsed(_ context.Context, id uuid.UUID, now time.Time) error {
	r.updateLastUsedCalls++
	r.lastUpdateID = id
	r.lastUpdateTime = now
	if r.updateLastUsedErr != nil {
		return r.updateLastUsedErr
	}

	key, ok := r.keys[id]
	if !ok {
		return apikey.ErrNotFound
	}
	updatedAt := now
	key.LastUsedAt = &updatedAt

	return nil
}

func cloneKey(k apikey.Key) apikey.Key {
	clone := k
	clone.SecretHash = append([]byte(nil), k.SecretHash...)
	clone.Scopes = append([]string(nil), k.Scopes...)
	if k.BusinessLineID != nil {
		id := *k.BusinessLineID
		clone.BusinessLineID = &id
	}
	if k.ExpiresAt != nil {
		t := *k.ExpiresAt
		clone.ExpiresAt = &t
	}
	if k.RevokedAt != nil {
		t := *k.RevokedAt
		clone.RevokedAt = &t
	}
	if k.LastUsedAt != nil {
		t := *k.LastUsedAt
		clone.LastUsedAt = &t
	}

	return clone
}

type fakeAuditRecorder struct {
	entries []*audit.Entry
	err     error
}

func (r *fakeAuditRecorder) Create(_ context.Context, e *audit.Entry) (*audit.Entry, error) {
	if r.err != nil {
		return nil, r.err
	}
	r.entries = append(r.entries, e)
	return e, nil
}

type fakeTransactor struct {
	repo  *fakeRepository
	audit *fakeAuditRecorder
	err   error
}

func (t *fakeTransactor) WithinTx(ctx context.Context, fn func(repos apikey.Repositories) error) error {
	if t.err != nil {
		return t.err
	}

	return fn(apikey.Repositories{APIKeys: t.repo, Audit: t.audit})
}

func newServiceForTest(repo *fakeRepository) (*apikey.Service, *fakeAuditRecorder) {
	recorder := &fakeAuditRecorder{}
	transactor := &fakeTransactor{repo: repo, audit: recorder}
	service, err := apikey.NewService(repo, transactor, apikey.Config{
		Now: func() time.Time { return serviceNow },
	})
	if err != nil {
		panic(err)
	}

	return service, recorder
}

func TestNewServiceValidatesConfig(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	transactor := &fakeTransactor{repo: repo, audit: &fakeAuditRecorder{}}

	_, err := apikey.NewService(nil, transactor, apikey.Config{})
	require.ErrorIs(t, err, apikey.ErrInvalidConfig)

	_, err = apikey.NewService(repo, nil, apikey.Config{})
	require.ErrorIs(t, err, apikey.ErrInvalidConfig)

	_, err = apikey.NewService(repo, transactor, apikey.Config{LastUsedThrottle: -time.Second})
	require.ErrorIs(t, err, apikey.ErrInvalidConfig)
}

func TestServiceList(t *testing.T) {
	t.Parallel()

	key := apikey.Key{ID: uuid.New(), Name: "CI"}
	repo := newFakeRepository()
	repo.listKeys = []apikey.Key{key}
	service, _ := newServiceForTest(repo)

	keys, err := service.List(t.Context(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, []apikey.Key{key}, keys)
}

func TestServiceCreate(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	userID := uuid.New()
	actor := audit.UserActor(userID)
	expiresAt := serviceNow.Add(24 * time.Hour)
	businessLineID := uuid.New()
	repo := newFakeRepository()
	service, recorder := newServiceForTest(repo)

	result, err := service.Create(t.Context(), actor, companyID, apikey.CreateInput{
		Name:           "  CI key  ",
		Scopes:         []string{"customers:write", "customers:read", "customers:write"},
		ExpiresAt:      &expiresAt,
		BusinessLineID: &businessLineID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Key)

	created := result.Key
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, companyID, created.CompanyID)
	assert.Equal(t, "CI key", created.Name)
	assert.Equal(t, []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite}, created.Scopes)
	assert.Equal(t, userID, created.CreatedByUserID)
	assert.Equal(t, serviceNow, created.CreatedAt)
	require.NotNil(t, created.ExpiresAt)
	assert.Equal(t, expiresAt, *created.ExpiresAt)
	assert.Nil(t, created.RevokedAt)
	assert.Nil(t, created.LastUsedAt)
	require.NotNil(t, created.BusinessLineID)
	assert.Equal(t, businessLineID, *created.BusinessLineID)

	keyID, _, ok := apikey.ParseToken(result.Secret)
	require.True(t, ok)
	assert.Equal(t, created.KeyID, keyID)
	assert.Equal(t, apikey.HashToken(result.Secret), created.SecretHash)

	stored, ok := repo.keys[created.ID]
	require.True(t, ok)
	assert.Equal(t, created.SecretHash, stored.SecretHash)

	require.Len(t, recorder.entries, 1)
	entry := recorder.entries[0]
	assert.Equal(t, companyID, entry.CompanyID)
	assert.Equal(t, actor, entry.Actor)
	assert.Equal(t, audit.EntityTypeAPIKey, entry.RootEntityType)
	assert.Equal(t, created.ID, entry.RootEntityID)
	assert.Equal(t, audit.EntityTypeAPIKey, entry.EntityType)
	assert.Equal(t, created.ID, entry.EntityID)
	assert.Equal(t, audit.ActionAPIKeyCreated, entry.Action)
	assert.Equal(t, serviceNow, entry.CreatedAt)
	assert.JSONEq(t,
		`{"name":[null,"CI key"],"scopes":[null,["customers:read","customers:write"]],"expires_at":[null,"2026-12-27T10:00:00Z"],"business_line_id":[null,"`+businessLineID.String()+`"]}`,
		string(entry.Changes),
	)
	assert.NotContains(t, string(entry.Changes), result.Secret)

	withoutExpiry, err := service.Create(t.Context(), actor, companyID, apikey.CreateInput{
		Name:   "No expiry",
		Scopes: []string{"customers:read"},
	})
	require.NoError(t, err)
	assert.Nil(t, withoutExpiry.Key.BusinessLineID)
	require.Len(t, recorder.entries, 2)
	assert.JSONEq(t,
		`{"name":[null,"No expiry"],"scopes":[null,["customers:read"]],"expires_at":[null,null],"business_line_id":[null,null]}`,
		string(recorder.entries[1].Changes),
	)
	assert.NotNil(t, withoutExpiry.Key)
}

func TestServiceCreateRetriesKeyIDCollision(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	repo.createCollisions = 2
	service, recorder := newServiceForTest(repo)

	result, err := service.Create(t.Context(), audit.UserActor(uuid.New()), uuid.New(), apikey.CreateInput{
		Name:   "CI key",
		Scopes: []string{"customers:read"},
	})
	require.NoError(t, err)
	assert.Equal(t, 3, repo.createCalls)
	require.NotNil(t, result)
	require.Len(t, recorder.entries, 1)

	repo.createCollisions = 3
	_, err = service.Create(t.Context(), audit.UserActor(uuid.New()), uuid.New(), apikey.CreateInput{
		Name:   "CI key",
		Scopes: []string{"customers:read"},
	})
	require.ErrorIs(t, err, apikey.ErrKeyIDTaken)
}

func TestServiceCreateValidation(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	repo := newFakeRepository()
	service, recorder := newServiceForTest(repo)

	past := serviceNow.Add(-time.Second)

	cases := []struct {
		name  string
		actor audit.Actor
		input apikey.CreateInput
		err   error
	}{
		{
			name:  "empty name",
			actor: actor,
			input: apikey.CreateInput{Name: "  ", Scopes: []string{"customers:read"}},
			err:   apikey.ErrInvalidName,
		},
		{
			name:  "unknown scope",
			actor: actor,
			input: apikey.CreateInput{Name: "CI", Scopes: []string{"customers:delete"}},
			err:   apikey.ErrInvalidScopes,
		},
		{
			name:  "no scopes",
			actor: actor,
			input: apikey.CreateInput{Name: "CI"},
			err:   apikey.ErrInvalidScopes,
		},
		{
			name:  "past expiry",
			actor: actor,
			input: apikey.CreateInput{Name: "CI", Scopes: []string{"customers:read"}, ExpiresAt: &past},
			err:   apikey.ErrInvalidExpiry,
		},
		{
			name:  "expiry equal to now",
			actor: actor,
			input: apikey.CreateInput{Name: "CI", Scopes: []string{"customers:read"}, ExpiresAt: &serviceNow},
			err:   apikey.ErrInvalidExpiry,
		},
		{
			name:  "invalid actor",
			actor: audit.Actor{Type: audit.ActorTypeUser, ID: "not-a-uuid"},
			input: apikey.CreateInput{Name: "CI", Scopes: []string{"customers:read"}},
			err:   apikey.ErrInvalidActor,
		},
		{
			name:  "system actor",
			actor: audit.SystemActor(),
			input: apikey.CreateInput{Name: "CI", Scopes: []string{"customers:read"}},
			err:   apikey.ErrInvalidActor,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := service.Create(t.Context(), tc.actor, companyID, tc.input)
			require.ErrorIs(t, err, tc.err)
		})
	}

	assert.Equal(t, 0, repo.createCalls)
	assert.Empty(t, recorder.entries)
}

func TestServiceCreatePropagatesAuditError(t *testing.T) {
	t.Parallel()

	repo := newFakeRepository()
	recorder := &fakeAuditRecorder{err: errors.New("audit down")}
	transactor := &fakeTransactor{repo: repo, audit: recorder}
	service, err := apikey.NewService(repo, transactor, apikey.Config{Now: func() time.Time { return serviceNow }})
	require.NoError(t, err)

	_, err = service.Create(t.Context(), audit.UserActor(uuid.New()), uuid.New(), apikey.CreateInput{
		Name:   "CI",
		Scopes: []string{"customers:read"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "audit down")
}

func TestServiceRevoke(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	otherCompanyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	key := apikey.Key{
		ID:        uuid.New(),
		CompanyID: companyID,
		Name:      "CI key",
		KeyID:     "0123456789abcdef",
		Scopes:    []string{"customers:read"},
		CreatedAt: serviceNow.Add(-time.Hour),
	}
	repo := newFakeRepository(key)
	service, recorder := newServiceForTest(repo)

	revoked, err := service.Revoke(t.Context(), actor, companyID, key.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	assert.Equal(t, serviceNow, *revoked.RevokedAt)

	require.Len(t, recorder.entries, 1)
	entry := recorder.entries[0]
	assert.Equal(t, companyID, entry.CompanyID)
	assert.Equal(t, actor, entry.Actor)
	assert.Equal(t, audit.EntityTypeAPIKey, entry.RootEntityType)
	assert.Equal(t, key.ID, entry.RootEntityID)
	assert.Equal(t, audit.EntityTypeAPIKey, entry.EntityType)
	assert.Equal(t, key.ID, entry.EntityID)
	assert.Equal(t, audit.ActionAPIKeyRevoked, entry.Action)
	assert.JSONEq(t, `{"revoked_at":[null,"2026-12-26T10:00:00Z"]}`, string(entry.Changes))
	assert.Equal(t, serviceNow, entry.CreatedAt)

	again, err := service.Revoke(t.Context(), actor, companyID, key.ID)
	require.NoError(t, err)
	require.NotNil(t, again.RevokedAt)
	assert.Equal(t, serviceNow, *again.RevokedAt)
	assert.Len(t, recorder.entries, 1)

	_, err = service.Revoke(t.Context(), actor, otherCompanyID, key.ID)
	require.ErrorIs(t, err, apikey.ErrNotFound)
	_, err = service.Revoke(t.Context(), actor, companyID, uuid.New())
	require.ErrorIs(t, err, apikey.ErrNotFound)
	_, err = service.Revoke(t.Context(), actor, companyID, uuid.Nil)
	require.ErrorIs(t, err, apikey.ErrNotFound)
	assert.Len(t, recorder.entries, 1)
}

func TestServiceRevokeHandlesConcurrentRevoke(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	actor := audit.UserActor(uuid.New())
	key := apikey.Key{ID: uuid.New(), CompanyID: companyID, Name: "CI", KeyID: "0123456789abcdef"}
	repo := newFakeRepository(key)
	repo.revokeErr = apikey.ErrNotFound
	service, recorder := newServiceForTest(repo)

	// Simulate another request revoking the key between the initial read and update.
	repo.revokeErr = nil
	_, err := repo.Revoke(t.Context(), key.ID, companyID, serviceNow)
	require.NoError(t, err)
	repo.revokeErr = apikey.ErrNotFound

	revoked, err := service.Revoke(t.Context(), actor, companyID, key.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	assert.Empty(t, recorder.entries)
}

func TestServiceAuthenticate(t *testing.T) {
	t.Parallel()

	companyID := uuid.New()
	token, err := apikey.GenerateToken()
	require.NoError(t, err)
	key := apikey.Key{
		ID:         uuid.New(),
		CompanyID:  companyID,
		Name:       "CI key",
		KeyID:      token.KeyID,
		SecretHash: token.Hash,
		Scopes:     []string{apikey.ScopeCustomersRead},
		CreatedAt:  serviceNow.Add(-time.Hour),
	}

	t.Run("valid token updates last used", func(t *testing.T) {
		t.Parallel()

		repo := newFakeRepository(key)
		service, _ := newServiceForTest(repo)

		authenticated, err := service.Authenticate(t.Context(), companyID, token.Value)
		require.NoError(t, err)
		require.NotNil(t, authenticated)
		assert.Equal(t, key.ID, authenticated.ID)
		require.NotNil(t, authenticated.LastUsedAt)
		assert.Equal(t, serviceNow, *authenticated.LastUsedAt)
		assert.Equal(t, 1, repo.updateLastUsedCalls)
		assert.Equal(t, key.ID, repo.lastUpdateID)
		assert.Equal(t, serviceNow, repo.lastUpdateTime)
	})

	t.Run("throttles last used updates", func(t *testing.T) {
		t.Parallel()

		recent := serviceNow.Add(-time.Minute)
		recentKey := key
		recentKey.LastUsedAt = &recent
		repo := newFakeRepository(recentKey)
		service, _ := newServiceForTest(repo)

		authenticated, err := service.Authenticate(t.Context(), companyID, token.Value)
		require.NoError(t, err)
		assert.Equal(t, 0, repo.updateLastUsedCalls)
		require.NotNil(t, authenticated.LastUsedAt)
		assert.Equal(t, recent, *authenticated.LastUsedAt)
	})

	t.Run("updates after throttle elapses", func(t *testing.T) {
		t.Parallel()

		stale := serviceNow.Add(-6 * time.Minute)
		staleKey := key
		staleKey.LastUsedAt = &stale
		repo := newFakeRepository(staleKey)
		service, _ := newServiceForTest(repo)

		_, err := service.Authenticate(t.Context(), companyID, token.Value)
		require.NoError(t, err)
		assert.Equal(t, 1, repo.updateLastUsedCalls)
	})

	t.Run("last used failure is non-fatal", func(t *testing.T) {
		t.Parallel()

		repo := newFakeRepository(key)
		repo.updateLastUsedErr = errors.New("db down")
		service, _ := newServiceForTest(repo)

		authenticated, err := service.Authenticate(t.Context(), companyID, token.Value)
		require.NoError(t, err)
		assert.Equal(t, key.ID, authenticated.ID)
		assert.Nil(t, authenticated.LastUsedAt)
	})

	t.Run("invalid tokens", func(t *testing.T) {
		t.Parallel()

		revokedAt := serviceNow.Add(-time.Minute)
		revokedKey := key
		revokedKey.RevokedAt = &revokedAt
		expiredAt := serviceNow.Add(-time.Second)
		expiredKey := key
		expiredKey.ID = uuid.New()
		expiredKey.ExpiresAt = &expiredAt

		cases := []struct {
			name      string
			repoKeys  []apikey.Key
			companyID uuid.UUID
			token     string
		}{
			{name: "empty token", repoKeys: []apikey.Key{key}, companyID: companyID, token: ""},
			{name: "malformed token", repoKeys: []apikey.Key{key}, companyID: companyID, token: "not-a-token"},
			{name: "missing key", repoKeys: nil, companyID: companyID, token: token.Value},
			{name: "wrong company", repoKeys: []apikey.Key{key}, companyID: uuid.New(), token: token.Value},
			{name: "nil company", repoKeys: []apikey.Key{key}, companyID: uuid.Nil, token: token.Value},
			{name: "wrong secret", repoKeys: []apikey.Key{key}, companyID: companyID, token: "ps_live_" + token.KeyID + "_" + string(make([]byte, 43))},
			{name: "revoked key", repoKeys: []apikey.Key{revokedKey}, companyID: companyID, token: token.Value},
			{name: "expired key", repoKeys: []apikey.Key{expiredKey}, companyID: companyID, token: token.Value},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				repo := newFakeRepository(tc.repoKeys...)
				service, _ := newServiceForTest(repo)

				authenticated, err := service.Authenticate(t.Context(), tc.companyID, tc.token)
				require.ErrorIs(t, err, apikey.ErrInvalidToken)
				assert.Nil(t, authenticated)
				assert.Equal(t, 0, repo.updateLastUsedCalls)
			})
		}
	})

	t.Run("repository errors propagate", func(t *testing.T) {
		t.Parallel()

		repo := newFakeRepository(key)
		repo.getErr = errors.New("db down")
		service, _ := newServiceForTest(repo)

		authenticated, err := service.Authenticate(t.Context(), companyID, token.Value)
		require.Error(t, err)
		assert.NotErrorIs(t, err, apikey.ErrInvalidToken)
		assert.Nil(t, authenticated)
	})
}
