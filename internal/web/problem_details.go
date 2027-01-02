package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	problemContentType    = "application/problem+json"
	noStoreCacheControl   = "no-store"
	externalAPIPathPrefix = "/api/external"
)

type ProblemError struct {
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Pointer   string `json:"pointer,omitempty"`
	Parameter string `json:"parameter,omitempty"`
	Header    string `json:"header,omitempty"`
}

type problemResponse struct {
	Type      string         `json:"type"`
	Title     string         `json:"title"`
	Status    int            `json:"status"`
	Detail    string         `json:"detail"`
	Instance  string         `json:"instance"`
	Code      string         `json:"code"`
	RequestID string         `json:"request_id"`
	Errors    []ProblemError `json:"errors,omitempty"`
}

// ProblemWriter renders RFC 9457 problem responses for the external API.
// It is configured once per process and is safe for path-aware error handlers.
type ProblemWriter struct {
	BaseURL string
}

func NewProblemWriter(baseURL string) *ProblemWriter {
	return &ProblemWriter{BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/")}
}

func (w *ProblemWriter) Abort(c *gin.Context, status int, code string) {
	w.AbortWithDetail(c, status, code, defaultProblemDetail(status, code), nil)
}

func defaultProblemDetail(status int, code string) string {
	switch code {
	case "unauthorized":
		return "Missing or invalid API key."
	case "insufficient_scope":
		return "The API key does not have the required scope."
	case "not_found":
		return "The requested resource was not found."
	case "invalid_request":
		return "The request is invalid."
	case "internal_error":
		return "An unexpected error occurred."
	case "email_taken":
		return "The email is already in use."
	case "tax_id_taken":
		return "The tax id is already in use."
	case "invalid_name":
		return "The name is invalid."
	case "invalid_email":
		return "The email is invalid."
	case "invalid_tax_id":
		return "The tax id is invalid."
	case "invalid_country_code":
		return "The country code is invalid."
	case "invalid_kind":
		return "The customer kind is invalid."
	case "invalid_business_line_id":
		return "The business line is invalid."
	default:
		return http.StatusText(status)
	}
}

func (w *ProblemWriter) AbortWithDetail(c *gin.Context, status int, code, detail string, errors []ProblemError) {
	baseURL := ""
	if w != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(w.BaseURL), "/")
	}

	title := http.StatusText(status)
	if title == "" {
		title = "Error"
	}
	if detail == "" {
		detail = title
	}

	body := problemResponse{
		Type:      baseURL + "/problems/" + code,
		Title:     title,
		Status:    status,
		Detail:    detail,
		Instance:  c.Request.URL.Path,
		Code:      code,
		RequestID: RequestIDFromContext(c),
		Errors:    errors,
	}

	data, err := json.Marshal(body)
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.Abort()
	c.Header("Cache-Control", noStoreCacheControl)
	c.Data(status, problemContentType, data)
}

func isExternalAPIPath(path string) bool {
	return path == externalAPIPathPrefix || strings.HasPrefix(path, externalAPIPathPrefix+"/")
}

func RecoveryMiddleware(problems *ProblemWriter) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		LoggerFromContext(c).Error("panic recovered", "panic", recovered)

		if isExternalAPIPath(c.Request.URL.Path) {
			problems.Abort(c, http.StatusInternalServerError, "internal_error")
			return
		}

		c.AbortWithStatus(http.StatusInternalServerError)
	})
}
