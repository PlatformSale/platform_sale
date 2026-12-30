package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/apikey"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeAPIKeyAuthenticator struct {
	key       *apikey.Key
	err       error
	token     string
	companyID uuid.UUID
	calls     int
}

func (a *fakeAPIKeyAuthenticator) Authenticate(_ context.Context, companyID uuid.UUID, token string) (*apikey.Key, error) {
	a.calls++
	a.companyID = companyID
	a.token = token
	if a.err != nil {
		return nil, a.err
	}
	if a.key != nil && a.key.CompanyID != uuid.Nil && a.key.CompanyID != companyID {
		return nil, apikey.ErrInvalidToken
	}

	return a.key, nil
}

func TestAPIKeyMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	resolver := &fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}

	run := func(t *testing.T, authenticator web.APIKeyAuthenticator, requiredScope, header string) (*httptest.ResponseRecorder, *apikey.Key) {
		t.Helper()

		var got *apikey.Key
		engine := gin.New()
		engine.Use(web.RequestIDMiddleware())
		engine.Use(web.TenantMiddleware(resolver, testProblemWriter()))
		engine.Use(web.NewAPIKeyMiddleware(authenticator, testProblemWriter()).Require(requiredScope))
		engine.GET("/api/external/v1/test", func(c *gin.Context) {
			got, _ = web.APIKeyFromContext(c)
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "http://"+tenant.Domain+"/api/external/v1/test", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		return rec, got
	}

	activeKey := &apikey.Key{
		ID:        uuid.New(),
		CompanyID: tenant.ID,
		Name:      "CI key",
		KeyID:     "0123456789abcdef",
		Scopes:    []string{apikey.ScopeCustomersRead},
	}

	t.Run("authenticates and stores key in context", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAPIKeyAuthenticator{key: activeKey}
		rec, got := run(t, auth, apikey.ScopeCustomersRead, "Bearer ps_live_0123456789abcdef_secret")

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "ps_live_0123456789abcdef_secret", auth.token)
		assert.Equal(t, tenant.ID, auth.companyID)
		require.NotNil(t, got)
		assert.Equal(t, activeKey.ID, got.ID)
	})

	t.Run("accepts case-insensitive bearer scheme", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAPIKeyAuthenticator{key: activeKey}
		rec, _ := run(t, auth, "", "bearer token")

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "token", auth.token)
	})

	t.Run("missing or malformed header", func(t *testing.T) {
		t.Parallel()

		headers := []string{
			"",
			"Basic abc",
			"Bearer",
			"Bearer ",
			"Bearer token extra",
			"Bearer  ",
		}

		for _, header := range headers {
			auth := &fakeAPIKeyAuthenticator{key: activeKey}
			rec, got := run(t, auth, "", header)

			requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/test")
			assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"), header)
			assert.Nil(t, got, header)
			assert.Equal(t, 0, auth.calls, header)
		}
	})

	t.Run("invalid token", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAPIKeyAuthenticator{err: apikey.ErrInvalidToken}
		rec, got := run(t, auth, "", "Bearer token")

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/test")
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Nil(t, got)
		assert.Equal(t, 1, auth.calls)
	})

	t.Run("key from another company is rejected by authenticator", func(t *testing.T) {
		t.Parallel()

		otherKey := *activeKey
		otherKey.CompanyID = uuid.New()
		auth := &fakeAPIKeyAuthenticator{key: &otherKey}
		rec, got := run(t, auth, "", "Bearer token")

		requireProblem(t, rec, http.StatusUnauthorized, "unauthorized", "/api/external/v1/test")
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		assert.Equal(t, tenant.ID, auth.companyID)
		assert.Nil(t, got)
	})

	t.Run("insufficient scope", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAPIKeyAuthenticator{key: activeKey}
		rec, got := run(t, auth, apikey.ScopeCustomersWrite, "Bearer token")

		requireProblem(t, rec, http.StatusForbidden, "insufficient_scope", "/api/external/v1/test")
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
		assert.Nil(t, got)
	})

	t.Run("internal error", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAPIKeyAuthenticator{err: errors.New("db down")}
		rec, got := run(t, auth, "", "Bearer token")

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/test")
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
		assert.Nil(t, got)
	})

	t.Run("missing authenticator", func(t *testing.T) {
		t.Parallel()

		rec, _ := run(t, nil, "", "Bearer token")

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/test")
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		engine.Use(web.RequestIDMiddleware())
		engine.Use(web.NewAPIKeyMiddleware(&fakeAPIKeyAuthenticator{key: activeKey}, testProblemWriter()).Require(""))
		engine.GET("/api/external/v1/protected", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "http://example.com/api/external/v1/protected", nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		requireProblem(t, rec, http.StatusInternalServerError, "internal_error", "/api/external/v1/protected")
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})
}
