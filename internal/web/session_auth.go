package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/session"
)

const (
	sessionContextKey = "platform_sale.session"
	csrfHeader        = "X-CSRF-Token"
)

type SessionAuthenticator interface {
	Authenticate(ctx context.Context, token string, companyID uuid.UUID) (*session.Session, error)
}

func sessionCookieName(secure bool) string {
	if secure {
		return "__Host-session"
	}

	return "session"
}

func tenantCSRFCookieName(secure bool) string {
	if secure {
		return "__Host-csrf"
	}

	return "csrf"
}

func setSessionCookie(w http.ResponseWriter, token string, expires time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName(secure),
		Value:    token,
		Path:     "/",
		Expires:  expires.UTC(),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName(secure),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func setCSRFCookie(w http.ResponseWriter, token string, ttl time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     tenantCSRFCookieName(secure),
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

type SessionMiddleware struct {
	authenticator SessionAuthenticator
	cookieSecure  bool
}

func NewSessionMiddleware(authenticator SessionAuthenticator, cookieSecure bool) *SessionMiddleware {
	return &SessionMiddleware{
		authenticator: authenticator,
		cookieSecure:  cookieSecure,
	}
}

func (m *SessionMiddleware) Require() gin.HandlerFunc {
	return func(c *gin.Context) {
		if m.authenticator == nil {
			slog.Error("authenticate session", "error", "session authenticator is not configured")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		tenant, ok := TenantFromContext(c)
		if !ok {
			slog.Error("authenticate session", "error", "tenant is missing from context")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		token, err := c.Cookie(sessionCookieName(m.cookieSecure))
		if err != nil || token == "" {
			abortJSON(c, http.StatusUnauthorized, "unauthorized")
			return
		}

		current, err := m.authenticator.Authenticate(c.Request.Context(), token, tenant.ID)
		if err != nil {
			if errors.Is(err, session.ErrInvalidToken) {
				clearSessionCookie(c.Writer, m.cookieSecure)
				abortJSON(c, http.StatusUnauthorized, "unauthorized")
				return
			}

			slog.Error("authenticate session", "error", err)
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		c.Set(sessionContextKey, current)
		c.Next()
	}
}

func SessionFromContext(c *gin.Context) (*session.Session, bool) {
	value, exists := c.Get(sessionContextKey)
	if !exists {
		return nil, false
	}

	current, ok := value.(*session.Session)
	return current, ok && current != nil
}

type CSRFMiddleware struct {
	codec        *csrf.Codec
	cookieSecure bool
}

func NewCSRFMiddleware(codec *csrf.Codec, cookieSecure bool) *CSRFMiddleware {
	return &CSRFMiddleware{
		codec:        codec,
		cookieSecure: cookieSecure,
	}
}

func (m *CSRFMiddleware) Require() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		if m.codec == nil {
			slog.Error("validate csrf", "error", "csrf codec is not configured")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		cookie, err := c.Cookie(tenantCSRFCookieName(m.cookieSecure))
		if err != nil {
			abortJSON(c, http.StatusForbidden, "invalid_csrf")
			return
		}

		if err := m.codec.Check(cookie, c.GetHeader(csrfHeader)); err != nil {
			abortJSON(c, http.StatusForbidden, "invalid_csrf")
			return
		}

		c.Next()
	}
}

func (m *CSRFMiddleware) Ensure(c *gin.Context) error {
	if m.codec == nil {
		return errors.New("csrf codec is not configured")
	}

	if cookie, err := c.Cookie(tenantCSRFCookieName(m.cookieSecure)); err == nil && m.codec.Verify(cookie) == nil {
		return nil
	}

	token, err := m.codec.Issue()
	if err != nil {
		return err
	}

	setCSRFCookie(c.Writer, token, m.codec.TTL(), m.cookieSecure)
	return nil
}
