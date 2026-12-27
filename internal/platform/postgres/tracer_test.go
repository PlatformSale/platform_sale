package postgres

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordHandler struct {
	records []slog.Record
}

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordHandler) Handle(_ context.Context, record slog.Record) error {
	h.records = append(h.records, record.Clone())
	return nil
}

func (h *recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *recordHandler) WithGroup(string) slog.Handler { return h }

func TestQueryTracerLogsQuery(t *testing.T) {
	handler := &recordHandler{}
	tracer := NewQueryTracer(slog.New(handler))

	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
		SQL:  "SELECT id FROM users WHERE id = $1",
		Args: []any{42},
	})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{
		CommandTag: pgconn.NewCommandTag("SELECT 1"),
	})

	require.Len(t, handler.records, 1)
	assert.Equal(t, slog.LevelInfo, handler.records[0].Level)

	attrs := recordAttrs(handler.records[0])
	assert.Equal(t, "SELECT id FROM users WHERE id = $1", attrs["sql"].String())
	assert.Equal(t, []any{42}, attrs["args"].Any())
	assert.Equal(t, slog.KindDuration, attrs["duration"].Kind())
	assert.Equal(t, int64(1), attrs["rows"].Int64())
	assert.NotContains(t, attrs, "error")
}

func TestQueryTracerLogsError(t *testing.T) {
	handler := &recordHandler{}
	tracer := NewQueryTracer(slog.New(handler))

	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
		SQL: "SELECT id FROM users",
	})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{
		CommandTag: pgconn.NewCommandTag("SELECT 1"),
		Err:        errors.New("query failed"),
	})

	require.Len(t, handler.records, 1)
	assert.Equal(t, slog.LevelWarn, handler.records[0].Level)

	attrs := recordAttrs(handler.records[0])
	err, ok := attrs["error"].Any().(error)
	require.True(t, ok)
	assert.EqualError(t, err, "query failed")
	assert.NotContains(t, attrs, "rows")
}

func TestQueryTracerSkipsRiverQueries(t *testing.T) {
	tests := []struct {
		name  string
		sql   string
		skips bool
	}{
		{name: "river job", sql: "SELECT id FROM river_job WHERE state = $1", skips: true},
		{name: "river leader", sql: "INSERT INTO river_leader (name) VALUES ($1)", skips: true},
		{name: "river job tags", sql: "SELECT * FROM river_job_tags", skips: true},
		{name: "column with river prefix", sql: "SELECT river_name FROM users", skips: false},
		{name: "table with river suffix", sql: "SELECT * FROM user_river_job", skips: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := &recordHandler{}
			tracer := NewQueryTracer(slog.New(handler))

			ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: tc.sql})
			tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{
				CommandTag: pgconn.NewCommandTag("SELECT 0"),
			})

			if tc.skips {
				assert.Empty(t, handler.records)
			} else {
				require.Len(t, handler.records, 1)
			}
		})
	}
}

func recordAttrs(record slog.Record) map[string]slog.Value {
	attrs := make(map[string]slog.Value, record.NumAttrs())
	record.Attrs(func(attr slog.Attr) bool {
		attrs[attr.Key] = attr.Value
		return true
	})
	return attrs
}
