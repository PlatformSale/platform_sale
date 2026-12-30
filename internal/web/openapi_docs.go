package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gin-gonic/gin"
	"go.yaml.in/yaml/v3"
)

const (
	openAPIDocsCSP           = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
	openAPISpecCacheControl  = "public, max-age=300"
	openAPIAssetCacheControl = "public, max-age=3600"
)

var openAPIDocsPageTemplate = template.Must(template.New("openapi-docs").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>PlatformSale API Documentation</title>
<link rel="icon" type="image/png" href="/openapi/docs/assets/favicon-32x32.png">
<link rel="stylesheet" href="/openapi/docs/assets/swagger-ui.css">
</head>
<body>
<div id="swagger-ui"></div>
<script src="/openapi/docs/assets/swagger-ui-bundle.js"></script>
<script src="/openapi/docs/assets/swagger-ui-standalone-preset.js"></script>
<script src="/openapi/docs/assets/docs.js" data-spec-url="/openapi/v1/openapi.json" data-interactive="{{if .Interactive}}true{{else}}false{{end}}"></script>
</body>
</html>
`))

type OpenAPIDocsHandler struct {
	specYAML []byte
	specJSON []byte
	assets   fs.FS
}

func NewOpenAPIDocsHandler(specYAML []byte) (*OpenAPIDocsHandler, error) {
	if len(specYAML) == 0 {
		return nil, errors.New("openapi specification is required")
	}

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc, err := loader.LoadFromData(specYAML)
	if err != nil {
		return nil, fmt.Errorf("load openapi specification: %w", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		return nil, fmt.Errorf("validate openapi specification: %w", err)
	}

	var raw any
	if err := yaml.Unmarshal(specYAML, &raw); err != nil {
		return nil, fmt.Errorf("parse openapi specification: %w", err)
	}
	specJSON, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("convert openapi specification to json: %w", err)
	}

	return &OpenAPIDocsHandler{
		specYAML: append([]byte(nil), specYAML...),
		specJSON: specJSON,
		assets:   OpenAPIAssets(),
	}, nil
}

func (h *OpenAPIDocsHandler) RegisterRoutes(engine *gin.Engine, interactive bool) error {
	if engine == nil {
		return errors.New("engine is required")
	}

	page, err := h.docsPage(interactive)
	if err != nil {
		return err
	}

	engine.GET("/openapi", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/openapi/docs")
	})
	engine.GET("/openapi/docs", func(c *gin.Context) {
		c.Header("Content-Security-Policy", openAPIDocsCSP)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Cache-Control", noCacheControl)
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	})
	engine.GET("/openapi/docs/assets/*filepath", h.serveAsset)
	engine.GET("/openapi/v1/openapi.yaml", h.serveYAML)
	engine.GET("/openapi/v1/openapi.json", h.serveJSON)

	return nil
}

func (h *OpenAPIDocsHandler) docsPage(interactive bool) ([]byte, error) {
	var out strings.Builder
	if err := openAPIDocsPageTemplate.Execute(&out, struct{ Interactive bool }{Interactive: interactive}); err != nil {
		return nil, fmt.Errorf("render openapi docs page: %w", err)
	}

	return []byte(out.String()), nil
}

func (h *OpenAPIDocsHandler) serveAsset(c *gin.Context) {
	name, ok := cleanOpenAPIAssetPath(c.Param("filepath"))
	if !ok {
		c.String(http.StatusNotFound, "not found")
		return
	}

	data, err := fs.ReadFile(h.assets, name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
			c.String(http.StatusNotFound, "not found")
			return
		}

		slog.Error("read openapi asset", "asset", name, "error", err)
		c.String(http.StatusInternalServerError, "internal error")
		return
	}

	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", openAPIAssetCacheControl)
	c.Data(http.StatusOK, contentType, data)
}

func (h *OpenAPIDocsHandler) serveYAML(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", openAPISpecCacheControl)
	c.Data(http.StatusOK, "application/yaml", h.specYAML)
}

func (h *OpenAPIDocsHandler) serveJSON(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", openAPISpecCacheControl)
	c.Data(http.StatusOK, "application/json", h.specJSON)
}

func cleanOpenAPIAssetPath(raw string) (string, bool) {
	if raw == "" || strings.Contains(raw, "..") || strings.ContainsAny(raw, "\\\x00") {
		return "", false
	}

	name := strings.TrimPrefix(raw, "/")
	if name == "" || name == "." || strings.HasPrefix(name, "/") || !fs.ValidPath(name) {
		return "", false
	}

	return name, true
}
