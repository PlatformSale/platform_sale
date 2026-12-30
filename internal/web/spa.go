package web

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	immutableCacheControl = "public, max-age=31536000, immutable"
	noCacheControl        = "no-cache"
)

// SPAHandler serves a single-page application from an fs.FS with fallback to
// index.html for client-side routes.
type SPAHandler struct {
	assets       fs.FS
	prefix       string
	index        []byte
	indexMissing bool
}

// NewSPAHandler creates a handler for an SPA mounted at prefix, for example
// "/office". The assets FS must contain index.html at its root.
func NewSPAHandler(assets fs.FS, prefix string) (*SPAHandler, error) {
	if assets == nil {
		return nil, errors.New("spa assets are required")
	}

	prefix = strings.TrimRight(strings.TrimSpace(prefix), "/")
	if prefix == "" || !strings.HasPrefix(prefix, "/") {
		return nil, fmt.Errorf("invalid spa prefix %q", prefix)
	}

	index, err := fs.ReadFile(assets, "index.html")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read spa index: %w", err)
	}

	return &SPAHandler{
		assets:       assets,
		prefix:       prefix,
		index:        index,
		indexMissing: err != nil,
	}, nil
}

// RegisterRoutes mounts the SPA routes on the engine.
func (h *SPAHandler) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("engine is required")
	}

	engine.GET(h.prefix, func(c *gin.Context) {
		target := h.prefix + "/"
		if c.Request.URL.RawQuery != "" {
			target += "?" + c.Request.URL.RawQuery
		}
		c.Redirect(http.StatusPermanentRedirect, target)
	})

	engine.GET(h.prefix+"/*filepath", h.serve)
	engine.HEAD(h.prefix+"/*filepath", h.serve)

	return nil
}

// RegisterAPINotFound makes unmatched /api routes respond with JSON 404 instead
// of falling through to any HTML handler. External API paths use RFC 9457
// problems.
func RegisterAPINotFound(engine *gin.Engine, problems *ProblemWriter) {
	engine.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if isExternalAPIPath(path) {
			problems.Abort(c, http.StatusNotFound, "not_found")
			return
		}
		if path == "/api" || strings.HasPrefix(path, "/api/") {
			abortJSON(c, http.StatusNotFound, "not_found")
			return
		}

		c.String(http.StatusNotFound, "not found")
	})
}

func (h *SPAHandler) serve(c *gin.Context) {
	name := strings.TrimPrefix(path.Clean("/"+c.Param("filepath")), "/")
	if name == "" {
		h.serveIndex(c)
		return
	}

	if data, err := fs.ReadFile(h.assets, name); err == nil {
		h.serveFile(c, name, data)
		return
	} else if !errors.Is(err, fs.ErrNotExist) {
		slog.Error("read spa asset", "asset", name, "error", err)
		c.String(http.StatusInternalServerError, "internal error")
		return
	}

	if path.Ext(name) == "" {
		h.serveIndex(c)
		return
	}

	c.String(http.StatusNotFound, "not found")
}

func (h *SPAHandler) serveIndex(c *gin.Context) {
	if h.indexMissing {
		slog.Error("serve office spa", "error", "embedded index.html is missing; build the office frontend")
		c.String(http.StatusServiceUnavailable, "office UI is not built")
		return
	}

	c.Header("Cache-Control", noCacheControl)
	h.writeFile(c, "index.html", h.index)
}

func (h *SPAHandler) serveFile(c *gin.Context, name string, data []byte) {
	cacheControl := noCacheControl
	if strings.HasPrefix(name, "assets/") {
		cacheControl = immutableCacheControl
	}
	c.Header("Cache-Control", cacheControl)
	h.writeFile(c, name, data)
}

func (h *SPAHandler) writeFile(c *gin.Context, name string, data []byte) {
	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		c.Header("Content-Type", contentType)
	}

	http.ServeContent(c.Writer, c.Request, path.Base(name), time.Time{}, bytes.NewReader(data))
}
