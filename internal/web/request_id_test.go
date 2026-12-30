package web_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/web"
)

type testLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *testLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *testLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRequestIDMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	run := func(t *testing.T, incoming string) (*httptest.ResponseRecorder, string, string) {
		t.Helper()

		var (
			contextID        string
			headerDuringCall string
		)
		engine := gin.New()
		engine.Use(web.RequestIDMiddleware())
		engine.GET("/test", func(c *gin.Context) {
			contextID = web.RequestIDFromContext(c)
			headerDuringCall = c.Writer.Header().Get("X-Request-ID")
			c.Status(http.StatusNoContent)
		})

		req := httptest.NewRequest(http.MethodGet, "http://example.com/test", nil)
		if incoming != "" {
			req.Header.Set("X-Request-ID", incoming)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		return rec, contextID, headerDuringCall
	}

	t.Run("accepts nginx request id", func(t *testing.T) {
		incoming := "0123456789abcdef0123456789abcdef"
		rec, contextID, headerDuringCall := run(t, incoming)

		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, incoming, rec.Header().Get("X-Request-ID"))
		assert.Equal(t, incoming, contextID)
		assert.Equal(t, incoming, headerDuringCall)
	})

	t.Run("accepts UUID and safe charset", func(t *testing.T) {
		for _, incoming := range []string{uuid.NewString(), "abc.DEF_123-xyz"} {
			rec, contextID, _ := run(t, incoming)

			assert.Equal(t, incoming, rec.Header().Get("X-Request-ID"))
			assert.Equal(t, incoming, contextID)
		}
	})

	t.Run("rejects invalid values and generates uuidv7", func(t *testing.T) {
		invalid := []string{
			"bad id",
			"bad/id",
			"leading ",
			strings.Repeat("a", 129),
			"has:colon",
		}

		for _, incoming := range invalid {
			rec, contextID, _ := run(t, incoming)

			generated := rec.Header().Get("X-Request-ID")
			assert.NotEmpty(t, generated)
			assert.NotEqual(t, incoming, generated)
			assert.Equal(t, generated, contextID)
			parsed, err := uuid.Parse(generated)
			require.NoError(t, err)
			assert.Equal(t, uuid.Version(7), parsed.Version())
		}
	})

	t.Run("empty header generates uuidv7", func(t *testing.T) {
		rec, contextID, _ := run(t, "")

		generated := rec.Header().Get("X-Request-ID")
		parsed, err := uuid.Parse(generated)
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(7), parsed.Version())
		assert.Equal(t, generated, contextID)
	})

	t.Run("logger carries request id", func(t *testing.T) {
		w := &testLogBuffer{}
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(w, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		engine := gin.New()
		engine.Use(web.RequestIDMiddleware())
		engine.GET("/test", func(c *gin.Context) {
			web.LoggerFromContext(c).Info("handled")
			c.Status(http.StatusNoContent)
		})

		req := httptest.NewRequest(http.MethodGet, "http://example.com/test", nil)
		req.Header.Set("X-Request-ID", "request-123")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, "request-123", rec.Header().Get("X-Request-ID"))
		assert.Contains(t, w.String(), `"request_id":"request-123"`)
		assert.Contains(t, w.String(), `"msg":"handled"`)
	})

	t.Run("problem request id matches response header", func(t *testing.T) {
		engine := gin.New()
		engine.Use(web.RequestIDMiddleware())
		web.RegisterAPINotFound(engine, testProblemWriter())

		req := httptest.NewRequest(http.MethodGet, "http://example.com/api/external/v1/missing", nil)
		req.Header.Set("X-Request-ID", "bad id")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		body := requireProblem(t, rec, http.StatusNotFound, "not_found", "/api/external/v1/missing")
		assert.Regexp(t, `^[A-Za-z0-9._-]{1,128}$`, body.RequestID)
		parsed, err := uuid.Parse(body.RequestID)
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(7), parsed.Version())
	})
}
