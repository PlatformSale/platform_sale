package web_test

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/web"
)

func spaTestAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {
			Data: []byte("<!doctype html><html><body>office</body></html>"),
		},
		"assets/index-abc123.js": {
			Data: []byte("console.log('office');"),
		},
		"assets/index-abc123.css": {
			Data: []byte("body{margin:0}"),
		},
		"favicon.svg": {
			Data: []byte("<svg></svg>"),
		},
	}
}

func TestOfficeAssets(t *testing.T) {
	t.Parallel()

	assets := web.OfficeAssets()
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		if errors.Is(err, fs.ErrNotExist) && os.Getenv("REQUIRE_OFFICE_ASSETS") != "1" {
			t.Skip("office frontend is not built")
		}
		require.NoError(t, err)
	}

	entries, err := fs.ReadDir(assets, "assets")
	require.NoError(t, err)
	require.NotEmpty(t, entries)

	engine := newSPATestEngine(t, assets)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/", nil)

	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
}

func newSPATestEngine(t *testing.T, assets fs.FS) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	handler, err := web.NewSPAHandler(assets, "/office")
	require.NoError(t, err)

	engine := gin.New()
	require.NoError(t, handler.RegisterRoutes(engine))
	web.RegisterAPINotFound(engine, testProblemWriter())

	return engine
}

func TestSPAHandler(t *testing.T) {
	t.Parallel()

	t.Run("redirects /office to /office/", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office?next=1", nil)

		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusPermanentRedirect, rec.Code)
		assert.Equal(t, "/office/?next=1", rec.Header().Get("Location"))
	})

	t.Run("serves index without cache", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/", nil)

		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "office")
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	})

	t.Run("serves asset with immutable cache", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/assets/index-abc123.js", nil)

		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "console.log('office');", rec.Body.String())
		assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "javascript")
	})

	t.Run("falls back to index for client routes", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/orders/123", nil)

		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "office")
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	})

	t.Run("returns 404 for missing assets with extension", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/assets/missing.js", nil)

		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), "office")
	})

	t.Run("does not allow path traversal", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/../../secret.txt", nil)

		engine.ServeHTTP(rec, req)

		assert.NotEqual(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "secret")
	})

	t.Run("returns 503 when the frontend is not built", func(t *testing.T) {
		t.Parallel()

		assets := fstest.MapFS{"placeholder.txt": {Data: []byte("placeholder")}}
		engine := newSPATestEngine(t, assets)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://acme.example/office/", nil)

		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Contains(t, rec.Body.String(), "office UI is not built")
	})

	t.Run("supports HEAD requests", func(t *testing.T) {
		t.Parallel()

		engine := newSPATestEngine(t, spaTestAssets())
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodHead, "http://acme.example/office/assets/index-abc123.css", nil)

		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
	})
}

func TestSPANotFound(t *testing.T) {
	t.Parallel()

	engine := newSPATestEngine(t, spaTestAssets())

	apiRec := httptest.NewRecorder()
	engine.ServeHTTP(apiRec, httptest.NewRequest(http.MethodGet, "http://acme.example/api/unknown", nil))
	assert.Equal(t, http.StatusNotFound, apiRec.Code)
	assert.JSONEq(t, `{"error":"not_found"}`, apiRec.Body.String())

	otherRec := httptest.NewRecorder()
	engine.ServeHTTP(otherRec, httptest.NewRequest(http.MethodGet, "http://acme.example/unknown", nil))
	assert.Equal(t, http.StatusNotFound, otherRec.Code)
	assert.NotContains(t, otherRec.Body.String(), "office")
}

func TestNewSPAHandlerRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	_, err := web.NewSPAHandler(nil, "/office")
	require.Error(t, err)

	_, err = web.NewSPAHandler(spaTestAssets(), "office")
	require.Error(t, err)

	_, err = web.NewSPAHandler(spaTestAssets(), "/")
	require.Error(t, err)
}
