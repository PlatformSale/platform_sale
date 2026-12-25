package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/web"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

type fakeService struct {
	registerInput  *registration.RegisterInput
	registerResult *registration.RegisterResult
	registerErr    error
	registerCalls  int

	inspectToken string
	inspectErr   error
	inspectCalls int

	confirmToken  string
	confirmResult *registration.ConfirmResult
	confirmErr    error
	confirmCalls  int
}

func (f *fakeService) Register(_ context.Context, input registration.RegisterInput) (*registration.RegisterResult, error) {
	f.registerCalls++
	f.registerInput = &input
	return f.registerResult, f.registerErr
}

func (f *fakeService) InspectConfirmToken(token string) error {
	f.inspectCalls++
	f.inspectToken = token
	return f.inspectErr
}

func (f *fakeService) Confirm(_ context.Context, token string) (*registration.ConfirmResult, error) {
	f.confirmCalls++
	f.confirmToken = token
	return f.confirmResult, f.confirmErr
}

func setupHandler(t *testing.T) (*web.Handler, *gin.Engine, *csrf.Codec, *fakeService) {
	t.Helper()

	gin.SetMode(gin.TestMode)

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	codec, err := csrf.New([][]byte{testKey}, time.Hour, func() time.Time { return now })
	require.NoError(t, err)

	translations, err := i18n.New()
	require.NoError(t, err)

	service := &fakeService{}
	handler, err := web.New(service, codec, translations, false)
	require.NoError(t, err)

	engine := gin.New()
	require.NoError(t, handler.RegisterRoutes(engine))

	return handler, engine, codec, service
}

func csrfCookie(t *testing.T, codec *csrf.Codec) *http.Cookie {
	t.Helper()

	value, err := codec.Issue()
	require.NoError(t, err)
	return &http.Cookie{Name: "join_csrf", Value: value}
}

func postForm(engine *gin.Engine, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestWelcomeForm(t *testing.T) {
	t.Parallel()

	_, engine, _, _ := setupHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/join/welcome", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `<html lang="en">`)
	assert.Contains(t, body, `name="company_name"`)
	assert.Contains(t, body, `name="subdomain"`)
	assert.Contains(t, body, `name="email"`)
	assert.Contains(t, body, `name="csrf_token"`)

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	assert.Equal(t, "join_csrf", cookie.Name)
	assert.NotEmpty(t, cookie.Value)
	assert.Equal(t, "/join", cookie.Path)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.Equal(t, 3600, cookie.MaxAge)
	assert.Contains(t, body, cookie.Value)
}

func TestWelcomeFormReusesCSRFToken(t *testing.T) {
	t.Parallel()

	_, engine, _, _ := setupHandler(t)

	get := func(cookies ...*http.Cookie) (*httptest.ResponseRecorder, []*http.Cookie) {
		req := httptest.NewRequest(http.MethodGet, "/join/welcome", nil)
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec, rec.Result().Cookies()
	}

	rec1, cookies1 := get()
	require.Len(t, cookies1, 1)
	cookie1 := cookies1[0]
	assert.Contains(t, rec1.Body.String(), cookie1.Value)

	rec2, cookies2 := get(cookie1)
	require.Empty(t, cookies2)
	assert.Contains(t, rec2.Body.String(), cookie1.Value)

	form := welcomeForm()
	form.Set("csrf_token", cookie1.Value)
	rec3 := postForm(engine, "/join/welcome", form, cookie1)
	require.Equal(t, http.StatusSeeOther, rec3.Code)
}

func welcomeForm() url.Values {
	return url.Values{
		"company_name": {"Acme"},
		"subdomain":    {"acme"},
		"email":        {"owner@example.com"},
	}
}

func TestWelcomeSubmitRejectsCSRF(t *testing.T) {
	t.Parallel()

	t.Run("missing cookie", func(t *testing.T) {
		t.Parallel()

		_, engine, _, service := setupHandler(t)
		form := welcomeForm()
		form.Set("csrf_token", "token")
		rec := postForm(engine, "/join/welcome", form)

		require.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "Session expired")
		assert.Equal(t, 0, service.registerCalls)
	})

	t.Run("missing form token", func(t *testing.T) {
		t.Parallel()

		_, engine, codec, service := setupHandler(t)
		cookie := csrfCookie(t, codec)
		rec := postForm(engine, "/join/welcome", welcomeForm(), cookie)

		require.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, 0, service.registerCalls)
	})

	t.Run("mismatched token", func(t *testing.T) {
		t.Parallel()

		_, engine, codec, service := setupHandler(t)
		cookie := csrfCookie(t, codec)
		other := csrfCookie(t, codec)
		form := welcomeForm()
		form.Set("csrf_token", other.Value)
		rec := postForm(engine, "/join/welcome", form, cookie)

		require.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, 0, service.registerCalls)
	})
}

func TestWelcomeSubmitValidationError(t *testing.T) {
	t.Parallel()

	_, engine, codec, service := setupHandler(t)
	service.registerErr = company.ErrSubdomainReserved
	cookie := csrfCookie(t, codec)

	form := url.Values{
		"company_name": {"Acme"},
		"subdomain":    {"www"},
		"email":        {"owner@example.com"},
		"csrf_token":   {cookie.Value},
	}
	rec := postForm(engine, "/join/welcome", form, cookie)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "This subdomain is reserved.")
	assert.Contains(t, body, `value="Acme"`)
	assert.Contains(t, body, `value="www"`)
	assert.Contains(t, body, `value="owner@example.com"`)
	assert.Contains(t, body, cookie.Value)
	require.Equal(t, 1, service.registerCalls)
	require.NotNil(t, service.registerInput)
	assert.Equal(t, "Acme", service.registerInput.CompanyName)
	assert.Equal(t, "www", service.registerInput.Subdomain)
	assert.Equal(t, "owner@example.com", service.registerInput.Email)
}

func TestWelcomeSubmitInternalError(t *testing.T) {
	t.Parallel()

	_, engine, codec, service := setupHandler(t)
	service.registerErr = errors.New("database is down")
	cookie := csrfCookie(t, codec)

	form := url.Values{
		"company_name": {"Acme"},
		"subdomain":    {"acme"},
		"email":        {"owner@example.com"},
		"csrf_token":   {cookie.Value},
	}
	rec := postForm(engine, "/join/welcome", form, cookie)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "Could not create the company.")
}

func TestWelcomeSubmitSuccess(t *testing.T) {
	t.Parallel()

	_, engine, codec, service := setupHandler(t)
	cookie := csrfCookie(t, codec)

	form := url.Values{
		"company_name": {"Acme Ltd"},
		"subdomain":    {"acme"},
		"email":        {"owner@example.com"},
		"csrf_token":   {cookie.Value},
	}
	rec := postForm(engine, "/join/welcome", form, cookie)

	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/join/welcome/sent", rec.Header().Get("Location"))
	require.Equal(t, 1, service.registerCalls)
	require.NotNil(t, service.registerInput)
	assert.Equal(t, "Acme Ltd", service.registerInput.CompanyName)
	assert.Equal(t, "acme", service.registerInput.Subdomain)
	assert.Equal(t, "owner@example.com", service.registerInput.Email)
}

func TestWelcomeSentPage(t *testing.T) {
	t.Parallel()

	_, engine, _, _ := setupHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/join/welcome/sent", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Check your email")
}

func TestConfirmPage(t *testing.T) {
	t.Parallel()

	t.Run("valid token", func(t *testing.T) {
		t.Parallel()

		_, engine, _, service := setupHandler(t)
		req := httptest.NewRequest(http.MethodGet, "/join/confirm?token=abc", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `value="abc"`)
		assert.Contains(t, body, "Confirm email")
		assert.Equal(t, "abc", service.inspectToken)

		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, "join_csrf", cookies[0].Name)
	})

	t.Run("expired token", func(t *testing.T) {
		t.Parallel()

		_, engine, _, service := setupHandler(t)
		service.inspectErr = securetoken.ErrExpired
		req := httptest.NewRequest(http.MethodGet, "/join/confirm?token=abc", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "has expired")
		assert.NotContains(t, body, `<form`)
		assert.Empty(t, rec.Result().Cookies())
	})

	t.Run("invalid token", func(t *testing.T) {
		t.Parallel()

		_, engine, _, service := setupHandler(t)
		service.inspectErr = securetoken.ErrInvalidSignature
		req := httptest.NewRequest(http.MethodGet, "/join/confirm?token=abc", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "is invalid")
	})

	t.Run("missing token", func(t *testing.T) {
		t.Parallel()

		_, engine, _, service := setupHandler(t)
		req := httptest.NewRequest(http.MethodGet, "/join/confirm", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, service.inspectCalls)
	})
}

func TestConfirmSubmitRejectsCSRF(t *testing.T) {
	t.Parallel()

	_, engine, _, service := setupHandler(t)
	form := url.Values{"token": {"abc"}}
	rec := postForm(engine, "/join/confirm", form)

	require.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, 0, service.confirmCalls)
}

func TestConfirmSubmitSuccess(t *testing.T) {
	t.Parallel()

	_, engine, codec, service := setupHandler(t)
	cookie := csrfCookie(t, codec)
	form := url.Values{
		"token":      {"abc"},
		"csrf_token": {cookie.Value},
	}
	rec := postForm(engine, "/join/confirm", form, cookie)

	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/join/confirmed", rec.Header().Get("Location"))
	require.Equal(t, 1, service.confirmCalls)
	assert.Equal(t, "abc", service.confirmToken)
}

func TestConfirmSubmitInvalidToken(t *testing.T) {
	t.Parallel()

	t.Run("invalid token error", func(t *testing.T) {
		t.Parallel()

		_, engine, codec, service := setupHandler(t)
		service.confirmErr = registration.ErrInvalidToken
		cookie := csrfCookie(t, codec)
		form := url.Values{"token": {"abc"}, "csrf_token": {cookie.Value}}
		rec := postForm(engine, "/join/confirm", form, cookie)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "is invalid")
		assert.NotContains(t, body, `<form`)
	})

	t.Run("expired token error", func(t *testing.T) {
		t.Parallel()

		_, engine, codec, service := setupHandler(t)
		service.confirmErr = securetoken.ErrExpired
		cookie := csrfCookie(t, codec)
		form := url.Values{"token": {"abc"}, "csrf_token": {cookie.Value}}
		rec := postForm(engine, "/join/confirm", form, cookie)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "has expired")
	})

	t.Run("internal error", func(t *testing.T) {
		t.Parallel()

		_, engine, codec, service := setupHandler(t)
		service.confirmErr = errors.New("database is down")
		cookie := csrfCookie(t, codec)
		form := url.Values{"token": {"abc"}, "csrf_token": {cookie.Value}}
		rec := postForm(engine, "/join/confirm", form, cookie)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "Something went wrong")
	})
}

func TestConfirmedPage(t *testing.T) {
	t.Parallel()

	_, engine, _, _ := setupHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/join/confirmed", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Email confirmed")
}
