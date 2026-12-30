package web

import (
	"log/slog"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	requestIDContextKey = "platform_sale.request_id"
	loggerContextKey    = "platform_sale.logger"
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if !requestIDPattern.MatchString(id) {
			generated, err := uuid.NewV7()
			if err != nil {
				id = uuid.NewString()
			} else {
				id = generated.String()
			}
		}

		logger := slog.With("request_id", id)
		c.Set(requestIDContextKey, id)
		c.Set(loggerContextKey, logger)

		if isExternalAPIPath(c.Request.URL.Path) {
			c.Header("Cache-Control", noStoreCacheControl)
		}
		c.Header("X-Request-ID", id)

		c.Next()
	}
}

func RequestIDFromContext(c *gin.Context) string {
	if c == nil {
		return ""
	}

	value, exists := c.Get(requestIDContextKey)
	if !exists {
		return ""
	}

	id, _ := value.(string)
	return id
}

func LoggerFromContext(c *gin.Context) *slog.Logger {
	if c != nil {
		if value, exists := c.Get(loggerContextKey); exists {
			if logger, ok := value.(*slog.Logger); ok && logger != nil {
				return logger
			}
		}
	}

	return slog.Default()
}
