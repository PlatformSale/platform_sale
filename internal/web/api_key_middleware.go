package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/apikey"
)

const apiKeyContextKey = "platform_sale.api_key"

type APIKeyAuthenticator interface {
	Authenticate(ctx context.Context, companyID uuid.UUID, token string) (*apikey.Key, error)
}

type APIKeyMiddleware struct {
	authenticator APIKeyAuthenticator
}

func NewAPIKeyMiddleware(authenticator APIKeyAuthenticator) *APIKeyMiddleware {
	return &APIKeyMiddleware{authenticator: authenticator}
}

func (m *APIKeyMiddleware) Require(requiredScope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if m.authenticator == nil {
			slog.Error("authenticate api key", "error", "api key authenticator is not configured")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		tenant, ok := TenantFromContext(c)
		if !ok {
			slog.Error("authenticate api key", "error", "tenant is missing from context")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		token, ok := parseBearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortAPIKeyUnauthorized(c)
			return
		}

		key, err := m.authenticator.Authenticate(c.Request.Context(), tenant.ID, token)
		if err != nil {
			if errors.Is(err, apikey.ErrInvalidToken) {
				abortAPIKeyUnauthorized(c)
				return
			}

			slog.Error("authenticate api key", "error", err)
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		if requiredScope != "" && !key.HasScope(requiredScope) {
			abortJSON(c, http.StatusForbidden, "insufficient_scope")
			return
		}

		c.Set(apiKeyContextKey, key)
		c.Next()
	}
}

func APIKeyFromContext(c *gin.Context) (*apikey.Key, bool) {
	value, exists := c.Get(apiKeyContextKey)
	if !exists {
		return nil, false
	}

	key, ok := value.(*apikey.Key)
	return key, ok && key != nil
}

func parseBearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}

	token := strings.TrimSpace(parts[1])
	if token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}

	return token, true
}

func abortAPIKeyUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	abortJSON(c, http.StatusUnauthorized, "unauthorized")
}
