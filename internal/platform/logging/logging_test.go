package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHandlerFormatsAttrsAndMultilineValues(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, false)).With("component", "postgres")

	logger.Info("sql query",
		"sql", "SELECT id\nFROM users",
		"count", 2,
	)

	output := buf.String()
	assert.NotContains(t, output, "\x1b[")
	assert.Contains(t, output, "INFO  sql query component=postgres count=2")
	assert.Contains(t, output, "    sql:\n        SELECT id\n        FROM users\n")
}

func TestHandlerColorsLevelsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, true))

	logger.Error("request failed", "error", errors.New("boom"))

	output := buf.String()
	assert.Contains(t, output, colorRed+"ERROR"+colorReset)
	assert.Contains(t, output, colorDim+"error"+colorReset+"="+colorRed+"boom"+colorReset)
}

func TestHandlerGroups(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, false)).WithGroup("request")

	logger.Info("started", "id", 1)

	assert.Contains(t, buf.String(), "request.id=1")
}
