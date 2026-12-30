package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/api/openapi"
	"github.com/PlatformSale/platform_sale/internal/web"
)

const expectedDocsCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

func newDocsTestEngine(t *testing.T, interactive bool) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	handler, err := web.NewOpenAPIDocsHandler(openapi.V1SpecYAML())
	require.NoError(t, err)

	engine := gin.New()
	engine.Use(web.RequestIDMiddleware())
	require.NoError(t, handler.RegisterRoutes(engine, interactive))

	return engine
}

func docsRequest(t *testing.T, engine *gin.Engine, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "http://acme.main-domain.com"+path, nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestNewOpenAPIDocsHandlerRejectsInvalidSpec(t *testing.T) {
	t.Parallel()

	_, err := web.NewOpenAPIDocsHandler(nil)
	require.Error(t, err)

	_, err = web.NewOpenAPIDocsHandler([]byte("openapi: [not valid"))
	require.Error(t, err)

	_, err = web.NewOpenAPIDocsHandler([]byte("openapi: 3.0.3\ninfo: {}\npaths: {}\n"))
	require.Error(t, err)
}

func TestOpenAPIDocsRoutes(t *testing.T) {
	t.Parallel()

	t.Run("redirects /openapi to docs", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, false)
		rec := docsRequest(t, engine, "/openapi", nil)

		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, "/openapi/docs", rec.Header().Get("Location"))
	})

	t.Run("serves interactive and read-only docs pages", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			interactive bool
			attr        string
		}{
			{interactive: true, attr: `data-interactive="true"`},
			{interactive: false, attr: `data-interactive="false"`},
		}

		for _, tc := range cases {
			engine := newDocsTestEngine(t, tc.interactive)
			rec := docsRequest(t, engine, "/openapi/docs", nil)

			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
			assert.Equal(t, expectedDocsCSP, rec.Header().Get("Content-Security-Policy"))
			assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
			assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
			assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			assert.NotEmpty(t, rec.Header().Get("X-Request-ID"))

			body := rec.Body.String()
			assert.Contains(t, body, tc.attr)
			assert.Contains(t, body, `data-spec-url="/openapi/v1/openapi.json"`)
			assert.Contains(t, body, `/openapi/docs/assets/swagger-ui.css`)
			assert.Contains(t, body, `/openapi/docs/assets/swagger-ui-bundle.js`)
			assert.Contains(t, body, `/openapi/docs/assets/docs.js`)
			assert.NotContains(t, body, "<script>")
		}
	})

	t.Run("docs page preserves incoming request id and works without one", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, true)

		preserved := docsRequest(t, engine, "/openapi/docs", map[string]string{"X-Request-ID": "docs-request-1"})
		assert.Equal(t, http.StatusOK, preserved.Code)
		assert.Equal(t, "docs-request-1", preserved.Header().Get("X-Request-ID"))

		without := docsRequest(t, engine, "/openapi/docs", nil)
		assert.Equal(t, http.StatusOK, without.Code)
		parsed, err := uuid.Parse(without.Header().Get("X-Request-ID"))
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(7), parsed.Version())
	})

	t.Run("serves docs assets", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, true)
		cases := []struct {
			path         string
			contentType  string
			bodyContains string
		}{
			{path: "/openapi/docs/assets/swagger-ui.css", contentType: "text/css", bodyContains: ".swagger-ui"},
			{path: "/openapi/docs/assets/swagger-ui-bundle.js", contentType: "javascript", bodyContains: "SwaggerUIBundle"},
			{path: "/openapi/docs/assets/swagger-ui-standalone-preset.js", contentType: "javascript", bodyContains: "SwaggerUIStandalonePreset"},
			{path: "/openapi/docs/assets/docs.js", contentType: "javascript", bodyContains: "validatorUrl: null"},
			{path: "/openapi/docs/assets/favicon-32x32.png", contentType: "image/png"},
			{path: "/openapi/docs/assets/LICENSE", contentType: "text/plain", bodyContains: "Apache"},
			{path: "/openapi/docs/assets/NOTICE", contentType: "text/plain"},
		}

		for _, tc := range cases {
			rec := docsRequest(t, engine, tc.path, nil)

			require.Equal(t, http.StatusOK, rec.Code, tc.path)
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.contentType, tc.path)
			assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"), tc.path)
			assert.Equal(t, "public, max-age=3600", rec.Header().Get("Cache-Control"), tc.path)
			assert.Empty(t, rec.Header().Get("ETag"), tc.path)
			assert.NotEmpty(t, rec.Body.Bytes(), tc.path)
			if tc.bodyContains != "" {
				assert.Contains(t, rec.Body.String(), tc.bodyContains, tc.path)
			}
		}
	})

	t.Run("docs.js config and no external requests", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, true)
		rec := docsRequest(t, engine, "/openapi/docs/assets/docs.js", nil)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "persistAuthorization: false")
		assert.Contains(t, body, "validatorUrl: null")
		assert.Contains(t, body, "supportedSubmitMethods")
		assert.Contains(t, body, "ps_live_*")
		assert.Contains(t, body, "customers:read")
		assert.Contains(t, body, "window.location.origin + '/api/external/v1'")
		assert.NotContains(t, body, "http://")
		assert.NotContains(t, body, "https://")
	})

	t.Run("rejects missing and traversal asset paths", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, true)
		for _, path := range []string{
			"/openapi/docs/assets/missing.js",
			"/openapi/docs/assets/../../go.mod",
			"/openapi/docs/assets/..%2F..%2Fgo.mod",
			"/openapi/docs/assets/../../internal/web/openapi_docs.go",
		} {
			rec := docsRequest(t, engine, path, nil)

			assert.NotEqual(t, http.StatusOK, rec.Code, path)
			assert.NotContains(t, rec.Body.String(), "module github.com", path)
			assert.NotContains(t, rec.Body.String(), "package web", path)
		}
	})

	t.Run("serves canonical yaml with cache headers and no etag", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, false)
		rec := docsRequest(t, engine, "/openapi/v1/openapi.yaml", nil)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/yaml", rec.Header().Get("Content-Type"))
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
		assert.Empty(t, rec.Header().Get("ETag"))
		assert.Equal(t, string(openapi.V1SpecYAML()), rec.Body.String())

		conditional := docsRequest(t, engine, "/openapi/v1/openapi.yaml", map[string]string{"If-None-Match": `"etag"`})
		assert.Equal(t, http.StatusOK, conditional.Code)
		assert.Empty(t, conditional.Header().Get("ETag"))
	})

	t.Run("serves derived json with cache headers and no etag", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, false)
		rec := docsRequest(t, engine, "/openapi/v1/openapi.json", nil)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
		assert.Empty(t, rec.Header().Get("ETag"))
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
		assert.Equal(t, "3.0.3", decoded["openapi"])

		conditional := docsRequest(t, engine, "/openapi/v1/openapi.json", map[string]string{"If-None-Match": `"etag"`})
		assert.Equal(t, http.StatusOK, conditional.Code)
		assert.Empty(t, conditional.Header().Get("ETag"))
	})

	t.Run("assets are not served from static prefix", func(t *testing.T) {
		t.Parallel()

		engine := newDocsTestEngine(t, true)
		rec := docsRequest(t, engine, "/static/swagger-ui.css", nil)
		assert.NotEqual(t, http.StatusOK, rec.Code)
		assert.False(t, strings.Contains(rec.Body.String(), ".swagger-ui"))
	})
}
