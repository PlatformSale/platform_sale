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
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeAuthenticator struct {
	current   *session.Session
	err       error
	token     string
	companyID uuid.UUID
}

func (a *fakeAuthenticator) Authenticate(_ context.Context, token string, companyID uuid.UUID) (*session.Session, error) {
	a.token = token
	a.companyID = companyID
	if a.err != nil {
		return nil, a.err
	}
	if a.current != nil && a.current.CompanyID != uuid.Nil && a.current.CompanyID != companyID {
		return nil, session.ErrInvalidToken
	}

	return a.current, nil
}

func TestSessionMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	resolver := &fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}
	activeSession := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: tenant.ID}

	run := func(t *testing.T, authenticator web.SessionAuthenticator, secure bool, cookie *http.Cookie) (*httptest.ResponseRecorder, *session.Session) {
		t.Helper()

		var got *session.Session
		engine := gin.New()
		engine.Use(web.TenantMiddleware(resolver, testProblemWriter()))
		engine.Use(web.NewSessionMiddleware(authenticator, secure).Require())
		engine.GET("/protected", func(c *gin.Context) {
			got, _ = web.SessionFromContext(c)
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "http://"+tenant.Domain+"/protected", nil)
		req.Host = tenant.Domain
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		return rec, got
	}

	t.Run("valid secure cookie", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAuthenticator{current: activeSession}
		rec, got := run(t, auth, true, &http.Cookie{Name: "__Host-session", Value: "token"})

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "token", auth.token)
		assert.Equal(t, tenant.ID, auth.companyID)
		require.NotNil(t, got)
		assert.Equal(t, activeSession.ID, got.ID)
	})

	t.Run("session from another company clears cookie", func(t *testing.T) {
		t.Parallel()

		otherSession := &session.Session{ID: uuid.New(), UserID: uuid.New(), CompanyID: uuid.New()}
		rec, got := run(t, &fakeAuthenticator{current: otherSession}, true, &http.Cookie{Name: "__Host-session", Value: "token"})

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Nil(t, got)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("valid insecure cookie", func(t *testing.T) {
		t.Parallel()

		auth := &fakeAuthenticator{current: activeSession}
		rec, got := run(t, auth, false, &http.Cookie{Name: "session", Value: "token"})

		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, got)
	})

	t.Run("missing cookie", func(t *testing.T) {
		t.Parallel()

		rec, got := run(t, &fakeAuthenticator{current: activeSession}, true, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Nil(t, got)
		assert.Contains(t, rec.Body.String(), "unauthorized")
	})

	t.Run("invalid token clears cookie", func(t *testing.T) {
		t.Parallel()

		rec, got := run(t, &fakeAuthenticator{err: session.ErrInvalidToken}, true, &http.Cookie{Name: "__Host-session", Value: "bad"})

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Nil(t, got)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Empty(t, cookies[0].Value)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("internal error", func(t *testing.T) {
		t.Parallel()

		rec, got := run(t, &fakeAuthenticator{err: errors.New("db down")}, true, &http.Cookie{Name: "__Host-session", Value: "token"})

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Nil(t, got)
	})

	t.Run("missing authenticator", func(t *testing.T) {
		t.Parallel()

		rec, _ := run(t, nil, true, &http.Cookie{Name: "__Host-session", Value: "token"})

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		engine.Use(web.NewSessionMiddleware(&fakeAuthenticator{current: activeSession}, true).Require())
		engine.GET("/protected", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "http://example.com/protected", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "token"})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestCSRFMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
	require.NoError(t, err)

	newEngine := func() *gin.Engine {
		middleware := web.NewCSRFMiddleware(codec, true)
		engine := gin.New()
		engine.GET("/issue", func(c *gin.Context) {
			require.NoError(t, middleware.Ensure(c))
			c.Status(http.StatusOK)
		})
		engine.POST("/protected", middleware.Require(), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		engine.GET("/read", middleware.Require(), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		return engine
	}

	issue := func(t *testing.T) *http.Cookie {
		t.Helper()

		rec := httptest.NewRecorder()
		newEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com/issue", nil))
		require.Equal(t, http.StatusOK, rec.Code)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		return cookies[0]
	}

	t.Run("issues readable host cookie", func(t *testing.T) {
		t.Parallel()

		cookie := issue(t)
		assert.Equal(t, "__Host-csrf", cookie.Name)
		assert.NotEmpty(t, cookie.Value)
		assert.False(t, cookie.HttpOnly)
		assert.True(t, cookie.Secure)
		assert.Equal(t, "/", cookie.Path)
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	})

	t.Run("allows get without token", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		newEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com/read", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("accepts matching cookie and header", func(t *testing.T) {
		t.Parallel()

		cookie := issue(t)
		req := httptest.NewRequest(http.MethodPost, "http://example.com/protected", nil)
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", cookie.Value)
		rec := httptest.NewRecorder()
		newEngine().ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("rejects missing and mismatched token", func(t *testing.T) {
		t.Parallel()

		cookie := issue(t)

		cases := []struct {
			name   string
			cookie *http.Cookie
			header string
		}{
			{name: "missing cookie", header: cookie.Value},
			{name: "missing header", cookie: cookie},
			{name: "mismatch", cookie: cookie, header: "other"},
			{name: "tampered cookie", cookie: &http.Cookie{Name: cookie.Name, Value: cookie.Value + "x"}, header: cookie.Value + "x"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(http.MethodPost, "http://example.com/protected", nil)
				if tc.cookie != nil {
					req.AddCookie(tc.cookie)
				}
				if tc.header != "" {
					req.Header.Set("X-CSRF-Token", tc.header)
				}
				rec := httptest.NewRecorder()
				newEngine().ServeHTTP(rec, req)

				assert.Equal(t, http.StatusForbidden, rec.Code)
			})
		}
	})

	t.Run("ensure reuses valid cookie", func(t *testing.T) {
		t.Parallel()

		cookie := issue(t)

		var token string
		middleware := web.NewCSRFMiddleware(codec, true)
		engine := gin.New()
		engine.GET("/issue", func(c *gin.Context) {
			require.NoError(t, middleware.Ensure(c))
			token, _ = c.Cookie("__Host-csrf")
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "http://example.com/issue", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, cookie.Value, token)
		assert.Empty(t, rec.Result().Cookies())
	})
}
