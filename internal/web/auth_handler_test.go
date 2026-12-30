package web_test

import (
	"context"
	"encoding/json"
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

	"github.com/PlatformSale/platform_sale/internal/auth"
	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/user"
	"github.com/PlatformSale/platform_sale/internal/web"
)

type fakeAuthService struct {
	requestInput    auth.RequestLinkInput
	requestErr      error
	requestCalls    int
	verifyToken     string
	verifyCompanyID uuid.UUID
	linkCompanyID   uuid.UUID
	verifyResult    *auth.VerifyLinkResult
	verifyErr       error
	verifyCalls     int
}

func (s *fakeAuthService) RequestLink(_ context.Context, input auth.RequestLinkInput) error {
	s.requestCalls++
	s.requestInput = input
	return s.requestErr
}

func (s *fakeAuthService) VerifyLink(_ context.Context, linkToken string, companyID uuid.UUID) (*auth.VerifyLinkResult, error) {
	s.verifyCalls++
	s.verifyToken = linkToken
	s.verifyCompanyID = companyID
	if s.verifyErr != nil {
		return nil, s.verifyErr
	}
	if s.linkCompanyID != uuid.Nil && s.linkCompanyID != companyID {
		return nil, session.ErrInvalidLink
	}

	return s.verifyResult, nil
}

type fakeLogout struct {
	sessionID uuid.UUID
	calls     int
	err       error
}

func (s *fakeLogout) Logout(_ context.Context, sessionID uuid.UUID) error {
	s.calls++
	s.sessionID = sessionID
	return s.err
}

type fakeUserGetter struct {
	byID map[uuid.UUID]*user.User
	err  error
}

func (g *fakeUserGetter) GetByID(_ context.Context, id uuid.UUID) (*user.User, error) {
	if g.err != nil {
		return nil, g.err
	}

	u, ok := g.byID[id]
	if !ok {
		return nil, user.ErrNotFound
	}

	return u, nil
}

type authTestEnv struct {
	engine        *gin.Engine
	authService   *fakeAuthService
	logout        *fakeLogout
	users         *fakeUserGetter
	authenticator *fakeAuthenticator
	tenant        *company.Company
	user          *user.User
	current       *session.Session
	codec         *csrf.Codec
}

func newAuthTestEnv(t *testing.T) *authTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	tenant := &company.Company{ID: uuid.New(), Domain: "acme.main-domain.com", State: company.StateActive}
	u := &user.User{ID: uuid.New(), CompanyID: tenant.ID, Email: "user@example.com", State: user.StateActive}
	current := &session.Session{ID: uuid.New(), UserID: u.ID, CompanyID: tenant.ID, ExpiresAt: time.Now().Add(time.Hour)}

	env := &authTestEnv{
		authService:   &fakeAuthService{},
		logout:        &fakeLogout{},
		users:         &fakeUserGetter{byID: map[uuid.UUID]*user.User{u.ID: u}},
		authenticator: &fakeAuthenticator{current: current},
		tenant:        tenant,
		user:          u,
		current:       current,
	}

	codec, err := csrf.New([][]byte{[]byte("0123456789abcdef0123456789abcdef")}, time.Hour, nil)
	require.NoError(t, err)
	env.codec = codec

	handler, err := web.NewAuthHandler(env.authService, env.logout, env.users, web.NewCSRFMiddleware(codec, true), true)
	require.NoError(t, err)

	engine := gin.New()
	api := engine.Group("/api")
	api.Use(web.TenantMiddleware(&fakeTenantResolver{companies: map[string]*company.Company{tenant.Domain: tenant}}, testProblemWriter()))
	require.NoError(t, handler.RegisterRoutes(api, web.NewSessionMiddleware(env.authenticator, true)))
	env.engine = engine

	return env
}

func (e *authTestEnv) do(method, path, body string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://acme.main-domain.com"+path, strings.NewReader(body))
	req.Host = e.tenant.Domain
	req.RemoteAddr = "203.0.113.10:1234"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func TestAuthHandlerRequestLink(t *testing.T) {
	t.Parallel()

	t.Run("accepts valid email", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)

		rec := env.do(http.MethodPost, "/api/auth/request-link", `{"email":"user@example.com"}`, map[string]string{"User-Agent": "agent"})

		require.Equal(t, http.StatusAccepted, rec.Code)
		assert.JSONEq(t, `{"status":"accepted"}`, rec.Body.String())
		require.Equal(t, 1, env.authService.requestCalls)
		assert.Equal(t, env.tenant.ID, env.authService.requestInput.CompanyID)
		assert.Equal(t, env.tenant.Domain, env.authService.requestInput.CompanyDomain)
		assert.Equal(t, "user@example.com", env.authService.requestInput.Email)
		assert.Equal(t, "203.0.113.10", env.authService.requestInput.IP.String())
		assert.Equal(t, "agent", env.authService.requestInput.UserAgent)
	})

	t.Run("malformed request", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(http.MethodPost, "/api/auth/request-link", `{"email":`, nil)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, env.authService.requestCalls)
	})

	t.Run("invalid email", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.authService.requestErr = user.ErrInvalidEmail
		rec := env.do(http.MethodPost, "/api/auth/request-link", `{"email":"bad"}`, nil)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_email"}`, rec.Body.String())
	})

	t.Run("internal error is hidden", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.authService.requestErr = errors.New("db down")
		rec := env.do(http.MethodPost, "/api/auth/request-link", `{"email":"user@example.com"}`, nil)

		assert.Equal(t, http.StatusAccepted, rec.Code)
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		engine := gin.New()
		handler, err := web.NewAuthHandler(env.authService, env.logout, env.users, web.NewCSRFMiddleware(env.codec, true), true)
		require.NoError(t, err)
		require.NoError(t, handler.RegisterRoutes(engine.Group("/api"), web.NewSessionMiddleware(env.authenticator, true)))

		req := httptest.NewRequest(http.MethodPost, "http://acme.main-domain.com/api/auth/request-link", strings.NewReader(`{"email":"user@example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestAuthHandlerVerifyLink(t *testing.T) {
	t.Parallel()

	expiresAt := time.Now().Add(12 * time.Hour).UTC().Truncate(time.Second)

	t.Run("sets cookies and returns user", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.authService.verifyResult = &auth.VerifyLinkResult{
			Session:      &session.Session{ID: env.current.ID, UserID: env.user.ID, CompanyID: env.tenant.ID, ExpiresAt: expiresAt},
			SessionToken: "session-token",
			User:         env.user,
		}

		rec := env.do(http.MethodPost, "/api/auth/verify-link", `{"token":"link-token"}`, nil)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "link-token", env.authService.verifyToken)
		assert.Equal(t, env.tenant.ID, env.authService.verifyCompanyID)

		var body struct {
			User struct {
				ID    string `json:"id"`
				Email string `json:"email"`
			} `json:"user"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, env.user.ID.String(), body.User.ID)
		assert.Equal(t, env.user.Email, body.User.Email)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 2)
		byName := make(map[string]*http.Cookie, len(cookies))
		for _, cookie := range cookies {
			byName[cookie.Name] = cookie
		}

		sessionCookie := byName["__Host-session"]
		require.NotNil(t, sessionCookie)
		assert.Equal(t, "session-token", sessionCookie.Value)
		assert.True(t, sessionCookie.HttpOnly)
		assert.True(t, sessionCookie.Secure)
		assert.Equal(t, "/", sessionCookie.Path)
		assert.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite)
		assert.True(t, sessionCookie.Expires.Equal(expiresAt))

		csrfCookie := byName["__Host-csrf"]
		require.NotNil(t, csrfCookie)
		assert.NotEmpty(t, csrfCookie.Value)
		assert.False(t, csrfCookie.HttpOnly)
		assert.True(t, csrfCookie.Secure)
	})

	t.Run("missing tenant", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		engine := gin.New()
		handler, err := web.NewAuthHandler(env.authService, env.logout, env.users, web.NewCSRFMiddleware(env.codec, true), true)
		require.NoError(t, err)
		require.NoError(t, handler.RegisterRoutes(engine.Group("/api"), web.NewSessionMiddleware(env.authenticator, true)))

		req := httptest.NewRequest(http.MethodPost, "http://acme.main-domain.com/api/auth/verify-link", strings.NewReader(`{"token":"link-token"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, 0, env.authService.verifyCalls)
		assert.Empty(t, rec.Result().Cookies())
	})

	t.Run("cross-tenant link is rejected without issuing cookies", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		otherTenant := &company.Company{ID: uuid.New(), Domain: "other.main-domain.com", State: company.StateActive}
		env.authService.linkCompanyID = otherTenant.ID
		env.authService.verifyResult = &auth.VerifyLinkResult{
			Session:      &session.Session{ID: uuid.New(), UserID: env.user.ID, CompanyID: otherTenant.ID, ExpiresAt: expiresAt},
			SessionToken: "session-token",
			User:         env.user,
		}

		rec := env.do(http.MethodPost, "/api/auth/verify-link", `{"token":"link-token"}`, nil)

		assert.Equal(t, env.tenant.ID, env.authService.verifyCompanyID)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_link"}`, rec.Body.String())
		assert.Empty(t, rec.Result().Cookies())
	})

	t.Run("invalid link", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.authService.verifyErr = session.ErrInvalidLink
		rec := env.do(http.MethodPost, "/api/auth/verify-link", `{"token":"bad"}`, nil)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_link"}`, rec.Body.String())
		assert.Empty(t, rec.Result().Cookies())
	})

	t.Run("empty token", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(http.MethodPost, "/api/auth/verify-link", `{"token":"  "}`, nil)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, env.authService.verifyCalls)
	})

	t.Run("malformed request", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(http.MethodPost, "/api/auth/verify-link", `not-json`, nil)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("internal error", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.authService.verifyErr = errors.New("db down")
		rec := env.do(http.MethodPost, "/api/auth/verify-link", `{"token":"link-token"}`, nil)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, rec.Result().Cookies())
	})
}

func TestAuthHandlerLogout(t *testing.T) {
	t.Parallel()

	t.Run("revokes session and clears cookie", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		csrfToken, err := env.codec.Issue()
		require.NoError(t, err)

		rec := env.do(
			http.MethodPost,
			"/api/auth/logout",
			"",
			map[string]string{"X-CSRF-Token": csrfToken},
			&http.Cookie{Name: "__Host-session", Value: "session-token"},
			&http.Cookie{Name: "__Host-csrf", Value: csrfToken},
		)

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Equal(t, 1, env.logout.calls)
		assert.Equal(t, env.current.ID, env.logout.sessionID)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Empty(t, cookies[0].Value)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("requires csrf", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(
			http.MethodPost,
			"/api/auth/logout",
			"",
			nil,
			&http.Cookie{Name: "__Host-session", Value: "session-token"},
		)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, 0, env.logout.calls)
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		csrfToken, err := env.codec.Issue()
		require.NoError(t, err)

		rec := env.do(
			http.MethodPost,
			"/api/auth/logout",
			"",
			map[string]string{"X-CSRF-Token": csrfToken},
			&http.Cookie{Name: "__Host-csrf", Value: csrfToken},
		)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.logout.calls)
	})

	t.Run("session from another tenant is rejected", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.current.CompanyID = uuid.New()
		csrfToken, err := env.codec.Issue()
		require.NoError(t, err)

		rec := env.do(
			http.MethodPost,
			"/api/auth/logout",
			"",
			map[string]string{"X-CSRF-Token": csrfToken},
			&http.Cookie{Name: "__Host-session", Value: "session-token"},
			&http.Cookie{Name: "__Host-csrf", Value: csrfToken},
		)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, 0, env.logout.calls)
		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("logout error", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.logout.err = errors.New("db down")
		csrfToken, err := env.codec.Issue()
		require.NoError(t, err)

		rec := env.do(
			http.MethodPost,
			"/api/auth/logout",
			"",
			map[string]string{"X-CSRF-Token": csrfToken},
			&http.Cookie{Name: "__Host-session", Value: "session-token"},
			&http.Cookie{Name: "__Host-csrf", Value: csrfToken},
		)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, rec.Result().Cookies())
	})
}

func TestAuthHandlerMe(t *testing.T) {
	t.Parallel()

	t.Run("returns current user and csrf cookie", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(http.MethodGet, "/api/auth/me", "", nil, &http.Cookie{Name: "__Host-session", Value: "session-token"})

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			User struct {
				ID    string `json:"id"`
				Email string `json:"email"`
			} `json:"user"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, env.user.ID.String(), body.User.ID)
		assert.Equal(t, env.user.Email, body.User.Email)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-csrf", cookies[0].Name)
		assert.False(t, cookies[0].HttpOnly)
	})

	t.Run("reuses valid csrf cookie", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		csrfToken, err := env.codec.Issue()
		require.NoError(t, err)

		rec := env.do(
			http.MethodGet,
			"/api/auth/me",
			"",
			nil,
			&http.Cookie{Name: "__Host-session", Value: "session-token"},
			&http.Cookie{Name: "__Host-csrf", Value: csrfToken},
		)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Result().Cookies())
	})

	t.Run("session from another tenant is rejected", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.current.CompanyID = uuid.New()
		rec := env.do(http.MethodGet, "/api/auth/me", "", nil, &http.Cookie{Name: "__Host-session", Value: "session-token"})

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("requires session", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		rec := env.do(http.MethodGet, "/api/auth/me", "", nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("deleted user", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.users.byID = nil
		rec := env.do(http.MethodGet, "/api/auth/me", "", nil, &http.Cookie{Name: "__Host-session", Value: "session-token"})

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "__Host-session", cookies[0].Name)
		assert.Equal(t, -1, cookies[0].MaxAge)
	})

	t.Run("internal error", func(t *testing.T) {
		t.Parallel()

		env := newAuthTestEnv(t)
		env.users.err = errors.New("db down")
		rec := env.do(http.MethodGet, "/api/auth/me", "", nil, &http.Cookie{Name: "__Host-session", Value: "session-token"})

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
