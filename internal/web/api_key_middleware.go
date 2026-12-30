package web

import (
	"context"
	"errors"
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
	problems      *ProblemWriter
}

func NewAPIKeyMiddleware(authenticator APIKeyAuthenticator, problems *ProblemWriter) *APIKeyMiddleware {
	return &APIKeyMiddleware{authenticator: authenticator, problems: problems}
}

func (m *APIKeyMiddleware) Require(requiredScope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		logger := LoggerFromContext(c)

		if m.authenticator == nil {
			logger.Error("authenticate api key", "error", "api key authenticator is not configured")
			m.problems.Abort(c, http.StatusInternalServerError, "internal_error")
			return
		}

		tenant, ok := TenantFromContext(c)
		if !ok {
			logger.Error("authenticate api key", "error", "tenant is missing from context")
			m.problems.Abort(c, http.StatusInternalServerError, "internal_error")
			return
		}

		token, ok := parseBearerToken(c.GetHeader("Authorization"))
		if !ok {
			m.abortUnauthorized(c)
			return
		}

		key, err := m.authenticator.Authenticate(c.Request.Context(), tenant.ID, token)
		if err != nil {
			if errors.Is(err, apikey.ErrInvalidToken) {
				m.abortUnauthorized(c)
				return
			}

			logger.Error("authenticate api key", "error", err)
			m.problems.Abort(c, http.StatusInternalServerError, "internal_error")
			return
		}
		if key == nil {
			logger.Error("authenticate api key", "error", "api key authenticator returned nil key")
			m.problems.Abort(c, http.StatusInternalServerError, "internal_error")
			return
		}

		if requiredScope != "" && !key.HasScope(requiredScope) {
			m.problems.Abort(c, http.StatusForbidden, "insufficient_scope")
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

func (m *APIKeyMiddleware) abortUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	m.problems.Abort(c, http.StatusUnauthorized, "unauthorized")
}
