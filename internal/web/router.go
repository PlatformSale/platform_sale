package web

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/PlatformSale/platform_sale/internal/platform/hostname"
)

type HostRouter struct {
	platformDomain string
	main           http.Handler
	tenant         http.Handler
}

func NewHostRouter(platformDomain string, main, tenant http.Handler) (*HostRouter, error) {
	normalized, err := hostname.Normalize(platformDomain)
	if err != nil {
		return nil, fmt.Errorf("normalize platform domain: %w", err)
	}
	if main == nil || tenant == nil {
		return nil, errors.New("main and tenant handlers are required")
	}

	return &HostRouter{
		platformDomain: normalized,
		main:           main,
		tenant:         tenant,
	}, nil
}

func (r *HostRouter) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	host := normalizeRequestHost(req.Host)

	switch {
	case host == r.platformDomain:
		r.main.ServeHTTP(w, req)
	case r.isTenantHost(host):
		r.tenant.ServeHTTP(w, req)
	default:
		http.NotFound(w, req)
	}
}

func (r *HostRouter) isTenantHost(host string) bool {
	label, ok := strings.CutSuffix(host, "."+r.platformDomain)
	if !ok || label == "" || strings.Contains(label, ".") {
		return false
	}

	normalized, err := hostname.Normalize(label)
	return err == nil && normalized == label
}

func normalizeRequestHost(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
}
