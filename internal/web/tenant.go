package web

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

const tenantContextKey = "platform_sale.tenant"

type TenantResolver interface {
	GetByDomain(ctx context.Context, domain string) (*company.Company, error)
}

func TenantMiddleware(companies TenantResolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		if companies == nil {
			slog.Error("resolve tenant", "error", "company resolver is not configured")
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}

		domain, ok := requestDomain(c.Request.Host)
		if !ok {
			abortJSON(c, http.StatusNotFound, "not_found")
			return
		}

		tenant, err := companies.GetByDomain(c.Request.Context(), domain)
		if err != nil {
			if errors.Is(err, company.ErrNotFound) {
				abortJSON(c, http.StatusNotFound, "not_found")
				return
			}

			slog.Error("resolve tenant", "domain", domain, "error", err)
			abortJSON(c, http.StatusInternalServerError, "internal_error")
			return
		}
		if tenant.State != company.StateActive {
			abortJSON(c, http.StatusNotFound, "not_found")
			return
		}

		c.Set(tenantContextKey, tenant)
		c.Next()
	}
}

func TenantFromContext(c *gin.Context) (*company.Company, bool) {
	value, exists := c.Get(tenantContextKey)
	if !exists {
		return nil, false
	}

	tenant, ok := value.(*company.Company)
	return tenant, ok && tenant != nil
}

func requestDomain(rawHost string) (string, bool) {
	host := rawHost
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	normalized, err := hostname.Normalize(strings.TrimSpace(host))
	if err != nil {
		return "", false
	}

	return normalized, true
}

func abortJSON(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"error": code})
}
