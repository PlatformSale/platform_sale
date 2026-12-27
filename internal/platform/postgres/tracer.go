package postgres

import (
	"context"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

var riverTablePattern = regexp.MustCompile(`\briver_(job|leader|queue|client|migration)\w*\b`)

type queryStart struct {
	at   time.Time
	sql  string
	args []any
}

type queryStartKey struct{}

// QueryTracer logs SQL queries at Info level for local development.
type QueryTracer struct {
	logger *slog.Logger
}

func NewQueryTracer(logger *slog.Logger) *QueryTracer {
	if logger == nil {
		logger = slog.Default()
	}

	return &QueryTracer{logger: logger.With("component", "postgres")}
}

func (t *QueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, queryStartKey{}, queryStart{
		at:   time.Now(),
		sql:  data.SQL,
		args: data.Args,
	})
}

func (t *QueryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	start, ok := ctx.Value(queryStartKey{}).(queryStart)
	if !ok {
		return
	}

	// Skip River's polling queries to keep local logs readable.
	if riverTablePattern.MatchString(start.sql) {
		return
	}

	level := slog.LevelInfo
	if data.Err != nil {
		level = slog.LevelWarn
	}

	attrs := []slog.Attr{
		slog.String("sql", start.sql),
		slog.Any("args", start.args),
		slog.Duration("duration", time.Since(start.at)),
	}
	if data.Err != nil {
		attrs = append(attrs, slog.Any("error", data.Err))
	} else {
		attrs = append(attrs, slog.Int64("rows", data.CommandTag.RowsAffected()))
	}

	t.logger.LogAttrs(ctx, level, "sql query", attrs...)
}
