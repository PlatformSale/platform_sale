package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/audit"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeAPIKeyService struct {
	listCalls     int
	listCompanyID uuid.UUID
	listRes       []apikey.Key
	listErr       error

	createCalls     int
	createActor     audit.Actor
	createCompanyID uuid.UUID
	createInput     apikey.CreateInput
	createRes       *apikey.CreateResult
	createErr       error

	revokeCalls     int
	revokeActor     audit.Actor
	revokeCompanyID uuid.UUID
	revokeID        uuid.UUID
	revokeRes       *apikey.Key
	revokeErr       error
}

func (s *fakeAPIKeyService) List(_ context.Context, companyID uuid.UUID) ([]apikey.Key, error) {
	s.listCalls++
	s.listCompanyID = companyID
	if s.listErr != nil {
		return nil, s.listErr
	}

	return s.listRes, nil
}

func (s *fakeAPIKeyService) Create(_ context.Context, actor audit.Actor, companyID uuid.UUID, input apikey.CreateInput) (*apikey.CreateResult, error) {
	s.createCalls++
	s.createActor = actor
	s.createCompanyID = companyID
	s.createInput = input
	if s.createErr != nil {
		return nil, s.createErr
	}

	return s.createRes, nil
}

func (s *fakeAPIKeyService) Revoke(_ context.Context, actor audit.Actor, companyID, id uuid.UUID) (*apikey.Key, error) {
	s.revokeCalls++
	s.revokeActor = actor
	s.revokeCompanyID = companyID
	s.revokeID = id
	if s.revokeErr != nil {
		return nil, s.revokeErr
	}

	return s.revokeRes, nil
}

type apiKeyTestEnv struct {
	engine  *gin.Engine
	service *fakeAPIKeyService
	tenant  *company.Company
	current *session.Session
	codec   *csrf.Codec
}

func newAPIKeyTestEnv(t *testing.T) *apiKeyTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}
	service := &fakeAPIKeyService{}
	codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
	require.NoError(t, err)

	handler, err := web.NewAPIKeyHandler(service)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api/office")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}, testProblemWriter()))
	require.NoError(t, handler.RegisterRoutes(
		api,
		web.NewSessionMiddleware(&fakeAuthenticator{current: current}, true),
		web.NewCSRFMiddleware(codec, true),
	))

	return &apiKeyTestEnv{
		engine:  engine,
		service: service,
		tenant:  tenant,
		current: current,
		codec:   codec,
	}
}

func (e *apiKeyTestEnv) do(method, path, body string, authenticated, withCSRF bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://acme.main-domain.com"+path, strings.NewReader(body))
	req.Host = e.tenant.Domain
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authenticated {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
	}
	if withCSRF {
		token, err := e.codec.Issue()
		if err != nil {
			panic(err)
		}
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: "__Host-csrf", Value: token})
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func TestAPIKeyHandlerList(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	expiresAt := time.Date(2099, 12, 26, 10, 0, 0, 0, time.UTC)
	lastUsedAt := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()

	t.Run("returns keys and available scopes", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		activeID := uuid.New()
		businessLineID := uuid.New()
		expiredAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		revokedAt := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
		env.service.listRes = []apikey.Key{
			{
				ID:              activeID,
				CompanyID:       env.tenant.ID,
				Name:            "CI key",
				KeyID:           "0123456789abcdef",
				SecretHash:      []byte("hash"),
				Scopes:          []string{apikey.ScopeCustomersRead, apikey.ScopeCustomersWrite},
				CreatedByUserID: userID,
				CreatedAt:       createdAt,
				ExpiresAt:       &expiresAt,
				LastUsedAt:      &lastUsedAt,
				BusinessLineID:  &businessLineID,
			},
			{
				ID:              uuid.New(),
				CompanyID:       env.tenant.ID,
				Name:            "Old key",
				KeyID:           "fedcba9876543210",
				Scopes:          []string{apikey.ScopeCustomersRead},
				CreatedByUserID: userID,
				CreatedAt:       createdAt,
				ExpiresAt:       &expiredAt,
			},
			{
				ID:              uuid.New(),
				CompanyID:       env.tenant.ID,
				Name:            "Revoked key",
				KeyID:           "aaaaaaaaaaaaaaaa",
				Scopes:          []string{apikey.ScopeCustomersRead},
				CreatedByUserID: userID,
				CreatedAt:       createdAt,
				RevokedAt:       &revokedAt,
			},
		}

		rec := env.do(http.MethodGet, "/api/office/api-keys", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.listCalls)
		assert.Equal(t, env.tenant.ID, env.service.listCompanyID)
		assert.JSONEq(t, `{
			"api_keys": [
				{
					"id": "`+env.service.listRes[0].ID.String()+`",
					"name": "CI key",
					"key_id": "0123456789abcdef",
					"key_prefix": "ps_live_0123456789abcdef",
					"scopes": ["customers:read", "customers:write"],
					"state": "active",
					"created_by_user_id": "`+userID.String()+`",
					"created_at": "2026-12-26T10:00:00Z",
					"expires_at": "2099-12-26T10:00:00Z",
					"revoked_at": null,
					"last_used_at": "2026-12-27T10:00:00Z",
					"business_line_id": "`+businessLineID.String()+`"
				},
				{
					"id": "`+env.service.listRes[1].ID.String()+`",
					"name": "Old key",
					"key_id": "fedcba9876543210",
					"key_prefix": "ps_live_fedcba9876543210",
					"scopes": ["customers:read"],
					"state": "expired",
					"created_by_user_id": "`+userID.String()+`",
					"created_at": "2026-12-26T10:00:00Z",
					"expires_at": "2020-01-01T00:00:00Z",
					"revoked_at": null,
					"last_used_at": null,
					"business_line_id": null
				},
				{
					"id": "`+env.service.listRes[2].ID.String()+`",
					"name": "Revoked key",
					"key_id": "aaaaaaaaaaaaaaaa",
					"key_prefix": "ps_live_aaaaaaaaaaaaaaaa",
					"scopes": ["customers:read"],
					"state": "revoked",
					"created_by_user_id": "`+userID.String()+`",
					"created_at": "2026-12-26T10:00:00Z",
					"expires_at": null,
					"revoked_at": "2026-12-27T00:00:00Z",
					"last_used_at": null,
					"business_line_id": null
				}
			],
			"available_scopes": ["customers:read", "customers:write"]
		}`, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "hash")
	})

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		rec := env.do(http.MethodGet, "/api/office/api-keys", "", true, false)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"api_keys":[],"available_scopes":["customers:read","customers:write"]}`, rec.Body.String())
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		rec := env.do(http.MethodGet, "/api/office/api-keys", "", false, false)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.service.listCalls)
	})

	t.Run("service error", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		env.service.listErr = errors.New("db down")
		rec := env.do(http.MethodGet, "/api/office/api-keys", "", true, false)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
	})
}

func TestAPIKeyHandlerCreate(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	expiresAt := time.Date(2099, 12, 26, 10, 0, 0, 0, time.UTC)
	keyID := uuid.New()
	createdKey := &apikey.Key{
		ID:              keyID,
		Name:            "CI key",
		KeyID:           "0123456789abcdef",
		Scopes:          []string{apikey.ScopeCustomersRead},
		CreatedByUserID: uuid.New(),
		CreatedAt:       createdAt,
	}

	t.Run("creates a key and returns one-time secret", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		businessLineID := uuid.New()
		key := *createdKey
		key.CompanyID = env.tenant.ID
		key.CreatedByUserID = env.current.UserID
		key.ExpiresAt = &expiresAt
		key.BusinessLineID = &businessLineID
		env.service.createRes = &apikey.CreateResult{
			Key:    &key,
			Secret: "ps_live_0123456789abcdef_secret",
		}

		rec := env.do(
			http.MethodPost,
			"/api/office/api-keys",
			`{"name":" CI key ","scopes":["customers:read"],"expires_at":"2099-12-26T10:00:00Z","business_line_id":"`+businessLineID.String()+`"}`,
			true,
			true,
		)

		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, 1, env.service.createCalls)
		assert.Equal(t, audit.UserActor(env.current.UserID), env.service.createActor)
		assert.Equal(t, env.tenant.ID, env.service.createCompanyID)
		assert.Equal(t, " CI key ", env.service.createInput.Name)
		assert.Equal(t, []string{"customers:read"}, env.service.createInput.Scopes)
		require.NotNil(t, env.service.createInput.ExpiresAt)
		assert.Equal(t, expiresAt, *env.service.createInput.ExpiresAt)
		require.NotNil(t, env.service.createInput.BusinessLineID)
		assert.Equal(t, businessLineID, *env.service.createInput.BusinessLineID)
		assert.JSONEq(t, `{
			"api_key": {
				"id": "`+key.ID.String()+`",
				"name": "CI key",
				"key_id": "0123456789abcdef",
				"key_prefix": "ps_live_0123456789abcdef",
				"scopes": ["customers:read"],
				"state": "active",
				"created_by_user_id": "`+env.current.UserID.String()+`",
				"created_at": "2026-12-26T10:00:00Z",
				"expires_at": "2099-12-26T10:00:00Z",
				"revoked_at": null,
				"last_used_at": null,
				"business_line_id": "`+businessLineID.String()+`"
			},
			"secret": "ps_live_0123456789abcdef_secret"
		}`, rec.Body.String())
	})

	t.Run("creates a company-wide key without business line", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		key := *createdKey
		key.CompanyID = env.tenant.ID
		key.CreatedByUserID = env.current.UserID
		env.service.createRes = &apikey.CreateResult{Key: &key, Secret: "ps_live_0123456789abcdef_secret"}

		for _, body := range []string{
			`{"name":"CI key","scopes":["customers:read"],"business_line_id":null}`,
			`{"name":"CI key","scopes":["customers:read"],"business_line_id":""}`,
			`{"name":"CI key","scopes":["customers:read"]}`,
		} {
			rec := env.do(http.MethodPost, "/api/office/api-keys", body, true, true)

			require.Equal(t, http.StatusCreated, rec.Code, body)
			assert.Nil(t, env.service.createInput.BusinessLineID, body)
			assert.JSONEq(t, `{
				"api_key": {
					"id": "`+key.ID.String()+`",
					"name": "CI key",
					"key_id": "0123456789abcdef",
					"key_prefix": "ps_live_0123456789abcdef",
					"scopes": ["customers:read"],
					"state": "active",
					"created_by_user_id": "`+env.current.UserID.String()+`",
					"created_at": "2026-12-26T10:00:00Z",
					"expires_at": null,
					"revoked_at": null,
					"last_used_at": null,
					"business_line_id": null
				},
				"secret": "ps_live_0123456789abcdef_secret"
			}`, rec.Body.String())
		}
	})

	t.Run("accepts null or empty expiry", func(t *testing.T) {
		t.Parallel()

		for _, body := range []string{
			`{"name":"CI key","scopes":["customers:read"],"expires_at":null}`,
			`{"name":"CI key","scopes":["customers:read"],"expires_at":""}`,
			`{"name":"CI key","scopes":["customers:read"]}`,
		} {
			env := newAPIKeyTestEnv(t)
			key := *createdKey
			key.CompanyID = env.tenant.ID
			env.service.createRes = &apikey.CreateResult{Key: &key, Secret: "ps_live_0123456789abcdef_secret"}

			rec := env.do(http.MethodPost, "/api/office/api-keys", body, true, true)

			require.Equal(t, http.StatusCreated, rec.Code, body)
			assert.Nil(t, env.service.createInput.ExpiresAt, body)
		}
	})

	t.Run("rejects invalid request", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)

		rec := env.do(http.MethodPost, "/api/office/api-keys", `{"name":`, true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(
			http.MethodPost,
			"/api/office/api-keys",
			`{"name":"CI key","scopes":["customers:read"],"expires_at":"tomorrow"}`,
			true,
			true,
		)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(
			http.MethodPost,
			"/api/office/api-keys",
			`{"name":"CI key","scopes":["customers:read"],"business_line_id":"not-a-uuid"}`,
			true,
			true,
		)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("requires CSRF", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		rec := env.do(http.MethodPost, "/api/office/api-keys", `{"name":"CI key","scopes":["customers:read"]}`, true, false)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.createCalls)
	})

	t.Run("maps domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "invalid name", err: apikey.ErrInvalidName, status: http.StatusUnprocessableEntity, code: "invalid_name"},
			{name: "invalid scopes", err: apikey.ErrInvalidScopes, status: http.StatusUnprocessableEntity, code: "invalid_scopes"},
			{name: "invalid expiry", err: apikey.ErrInvalidExpiry, status: http.StatusUnprocessableEntity, code: "invalid_expires_at"},
			{name: "invalid business line", err: apikey.ErrInvalidBusinessLineID, status: http.StatusUnprocessableEntity, code: "invalid_business_line_id"},
			{name: "internal", err: errors.New("db down"), status: http.StatusInternalServerError, code: "internal_error"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newAPIKeyTestEnv(t)
				env.service.createErr = tc.err
				rec := env.do(http.MethodPost, "/api/office/api-keys", `{"name":"CI key","scopes":["customers:read"]}`, true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})
}

func TestAPIKeyHandlerRevoke(t *testing.T) {
	t.Parallel()

	keyID := uuid.New()
	createdAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	revokedAt := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	t.Run("revokes a key", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)
		revoked := &apikey.Key{
			ID:              keyID,
			CompanyID:       env.tenant.ID,
			Name:            "CI key",
			KeyID:           "0123456789abcdef",
			Scopes:          []string{apikey.ScopeCustomersRead},
			CreatedByUserID: env.current.UserID,
			CreatedAt:       createdAt,
			RevokedAt:       &revokedAt,
		}
		env.service.revokeRes = revoked

		rec := env.do(http.MethodPost, "/api/office/api-keys/"+keyID.String()+"/revoke", "", true, true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.service.revokeCalls)
		assert.Equal(t, audit.UserActor(env.current.UserID), env.service.revokeActor)
		assert.Equal(t, env.tenant.ID, env.service.revokeCompanyID)
		assert.Equal(t, keyID, env.service.revokeID)
		assert.JSONEq(t, `{"api_key":{
			"id":"`+keyID.String()+`",
			"name":"CI key",
			"key_id":"0123456789abcdef",
			"key_prefix":"ps_live_0123456789abcdef",
			"scopes":["customers:read"],
			"state":"revoked",
			"created_by_user_id":"`+env.current.UserID.String()+`",
			"created_at":"2026-12-26T10:00:00Z",
			"expires_at":null,
			"revoked_at":"2026-12-27T10:00:00Z",
			"last_used_at":null,
			"business_line_id":null
		}}`, rec.Body.String())
	})

	t.Run("rejects invalid id and missing csrf", func(t *testing.T) {
		t.Parallel()

		env := newAPIKeyTestEnv(t)

		rec := env.do(http.MethodPost, "/api/office/api-keys/bad/revoke", "", true, true)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_request"}`, rec.Body.String())

		rec = env.do(http.MethodPost, "/api/office/api-keys/"+keyID.String()+"/revoke", "", true, false)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_csrf"}`, rec.Body.String())
		assert.Equal(t, 0, env.service.revokeCalls)
	})

	t.Run("maps domain errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{name: "not found", err: apikey.ErrNotFound, status: http.StatusNotFound, code: "not_found"},
			{name: "internal", err: errors.New("db down"), status: http.StatusInternalServerError, code: "internal_error"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				env := newAPIKeyTestEnv(t)
				env.service.revokeErr = tc.err
				rec := env.do(http.MethodPost, "/api/office/api-keys/"+keyID.String()+"/revoke", "", true, true)

				assert.Equal(t, tc.status, rec.Code)
				assert.JSONEq(t, `{"error":"`+tc.code+`"}`, rec.Body.String())
			})
		}
	})
}
