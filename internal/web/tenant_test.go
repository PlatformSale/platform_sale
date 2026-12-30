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

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeTenantResolver struct {
	companies map[string]*company.Company
	err       error
}

func (r *fakeTenantResolver) GetByDomain(_ context.Context, domain string) (*company.Company, error) {
	if r.err != nil {
		return nil, r.err
	}

	c, ok := r.companies[domain]
	if !ok {
		return nil, company.ErrNotFound
	}

	return c, nil
}

func testProblemWriter() *web.ProblemWriter {
	return web.NewProblemWriter("https://platform.example")
}

func TestTenantMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	active := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	pending := &company.Company{ID: uuid.New(), Domain: "pending.main-domain.com", State: company.StatePending}
	resolver := &fakeTenantResolver{
		companies: map[string]*company.Company{
			active.Domain:  active,
			pending.Domain: pending,
		},
	}

	engine := gin.New()
	engine.Use(web.TenantMiddleware(resolver, testProblemWriter()))
	engine.GET("/test", func(c *gin.Context) {
		tenant, ok := web.TenantFromContext(c)
		require.True(t, ok)
		c.JSON(http.StatusOK, gin.H{"tenant_id": tenant.ID})
	})

	cases := []struct {
		name       string
		host       string
		wantStatus int
		wantID     string
	}{
		{name: "active tenant", host: "acme.main-domain.com", wantStatus: http.StatusOK, wantID: active.ID.String()},
		{name: "uppercase and port", host: "ACME.main-domain.com:8080", wantStatus: http.StatusOK, wantID: active.ID.String()},
		{name: "trailing dot", host: "acme.main-domain.com.", wantStatus: http.StatusOK, wantID: active.ID.String()},
		{name: "unknown tenant", host: "unknown.main-domain.com", wantStatus: http.StatusNotFound},
		{name: "pending tenant", host: "pending.main-domain.com", wantStatus: http.StatusNotFound},
		{name: "invalid host", host: "bad host", wantStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "http://example.com/test", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()

			engine.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantID != "" {
				assert.Contains(t, rec.Body.String(), tc.wantID)
			}
		})
	}

	t.Run("resolver error", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		engine.Use(web.TenantMiddleware(&fakeTenantResolver{err: errors.New("db down")}, testProblemWriter()))
		engine.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "http://example.com/test", nil)
		req.Host = "acme.main-domain.com"
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("missing resolver", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		engine.Use(web.TenantMiddleware(nil, testProblemWriter()))
		engine.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com/test", nil))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
