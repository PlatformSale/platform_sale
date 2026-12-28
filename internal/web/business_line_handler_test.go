package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeBusinessLineLister struct {
	companyID uuid.UUID
	lines     []company.BusinessLine
	err       error
	calls     int
}

func (l *fakeBusinessLineLister) ListBusinessLines(_ context.Context, companyID uuid.UUID) ([]company.BusinessLine, error) {
	l.calls++
	l.companyID = companyID
	if l.err != nil {
		return nil, l.err
	}

	return l.lines, nil
}

type businessLineTestEnv struct {
	engine  *gin.Engine
	lister  *fakeBusinessLineLister
	tenant  *company.Company
	current *session.Session
}

func newBusinessLineTestEnv(t *testing.T) *businessLineTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}
	lister := &fakeBusinessLineLister{}

	handler, err := web.NewBusinessLineHandler(lister)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api/office")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}))
	require.NoError(t, handler.RegisterRoutes(api, web.NewSessionMiddleware(&fakeAuthenticator{current: current}, true)))

	return &businessLineTestEnv{
		engine:  engine,
		lister:  lister,
		tenant:  tenant,
		current: current,
	}
}

func (e *businessLineTestEnv) do(path string, authenticated bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com"+path, nil)
	req.Host = e.tenant.Domain
	if authenticated {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func TestBusinessLineHandlerList(t *testing.T) {
	t.Parallel()

	t.Run("returns tenant lines", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		line := company.BusinessLine{
			ID:        uuid.New(),
			CompanyID: env.tenant.ID,
			Name:      "Main business",
			State:     company.BusinessLineStateActive,
		}
		env.lister.lines = []company.BusinessLine{line}

		rec := env.do("/api/office/business-lines", true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, env.lister.calls)
		assert.Equal(t, env.tenant.ID, env.lister.companyID)
		assert.JSONEq(t, `{"business_lines":[{
			"id":"`+line.ID.String()+`",
			"name":"Main business",
			"state":"active"
		}]}`, rec.Body.String())
	})

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do("/api/office/business-lines", true)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"business_lines":[]}`, rec.Body.String())
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		rec := env.do("/api/office/business-lines", false)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.lister.calls)
	})

	t.Run("lister error", func(t *testing.T) {
		t.Parallel()

		env := newBusinessLineTestEnv(t)
		env.lister.err = errors.New("db down")
		rec := env.do("/api/office/business-lines", true)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		gin.SetMode(gin.TestMode)
		lister := &fakeBusinessLineLister{}
		handler, err := web.NewBusinessLineHandler(lister)
		require.NoError(t, err)
		auth := &fakeAuthenticator{current: &session.Session{ID: uuid.New(), UserID: uuid.New()}}
		engine := gin.New()
		require.NoError(t, handler.RegisterRoutes(engine.Group("/api/office"), web.NewSessionMiddleware(auth, true)))

		req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com/api/office/business-lines", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "session-token"})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"internal_error"}`, rec.Body.String())
		assert.Equal(t, 0, lister.calls)
	})
}
