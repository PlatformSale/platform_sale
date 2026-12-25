package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/web"
)

func TestHostRouter(t *testing.T) {
	t.Parallel()

	mainHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("main"))
	})
	tenantHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tenant"))
	})

	router, err := web.NewHostRouter("main-domain.com", mainHandler, tenantHandler)
	require.NoError(t, err)

	cases := []struct {
		host       string
		wantStatus int
		wantBody   string
	}{
		{host: "main-domain.com", wantStatus: http.StatusOK, wantBody: "main"},
		{host: "MAIN-DOMAIN.COM", wantStatus: http.StatusOK, wantBody: "main"},
		{host: "main-domain.com.", wantStatus: http.StatusOK, wantBody: "main"},
		{host: "main-domain.com:8080", wantStatus: http.StatusOK, wantBody: "main"},
		{host: "acme.main-domain.com", wantStatus: http.StatusOK, wantBody: "tenant"},
		{host: "Acme.Main-Domain.com:8080", wantStatus: http.StatusOK, wantBody: "tenant"},
		{host: "acme.main-domain.com.", wantStatus: http.StatusOK, wantBody: "tenant"},
		{host: "evilmain-domain.com", wantStatus: http.StatusNotFound},
		{host: "main-domain.com.evil.com", wantStatus: http.StatusNotFound},
		{host: "acme.main-domain.com.evil.com", wantStatus: http.StatusNotFound},
		{host: ".main-domain.com", wantStatus: http.StatusNotFound},
		{host: "a.b.main-domain.com", wantStatus: http.StatusNotFound},
		{host: "-acme.main-domain.com", wantStatus: http.StatusNotFound},
		{host: "acme-.main-domain.com", wantStatus: http.StatusNotFound},
		{host: "ac_me.main-domain.com", wantStatus: http.StatusNotFound},
		{host: "", wantStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "http://example.com/join/welcome", nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		require.Equal(t, tc.wantStatus, rec.Code, "host %q", tc.host)
		if tc.wantBody != "" {
			assert.Equal(t, tc.wantBody, rec.Body.String(), "host %q", tc.host)
		}
	}
}

func TestNewHostRouterRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	handler := http.NotFoundHandler()

	_, err := web.NewHostRouter("bad domain", handler, handler)
	require.Error(t, err)

	_, err = web.NewHostRouter("main-domain.com", nil, handler)
	require.Error(t, err)

	_, err = web.NewHostRouter("main-domain.com", handler, nil)
	require.Error(t, err)
}
