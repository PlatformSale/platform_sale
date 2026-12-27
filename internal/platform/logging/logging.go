package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	colorReset  = "\x1b[0m"
	colorDim    = "\x1b[2m"
	colorRed    = "\x1b[31m"
	colorGreen  = "\x1b[32m"
	colorYellow = "\x1b[33m"
	colorCyan   = "\x1b[36m"
)

type handler struct {
	mu     *sync.Mutex
	w      io.Writer
	level  slog.Level
	color  bool
	groups []string
	attrs  []slog.Attr
}

type attrLine struct {
	key   string
	value slog.Value
}

// Setup installs a human-readable slog handler when stderr is a terminal.
// Output kept non-terminal (files, pipes) uses the default slog format.
func Setup() {
	w := os.Stderr
	if !isTerminal(w) {
		return
	}

	useColor := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	slog.SetDefault(slog.New(NewHandler(w, useColor)))
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}

	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

func NewHandler(w io.Writer, color bool) slog.Handler {
	return &handler{
		mu:    &sync.Mutex{},
		w:     w,
		level: slog.LevelInfo,
		color: color,
	}
}

func (h *handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	next := *h
	next.attrs = append(slices.Clone(h.attrs), h.wrapGroups(attrs)...)
	return &next
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	next := *h
	next.groups = append(slices.Clone(h.groups), name)
	return &next
}

func (h *handler) Handle(_ context.Context, record slog.Record) error {
	var out strings.Builder

	h.writeHeader(&out, record)

	attrs := slices.Clone(h.attrs)
	recordAttrs := make([]slog.Attr, 0, record.NumAttrs())
	record.Attrs(func(attr slog.Attr) bool {
		recordAttrs = append(recordAttrs, attr)
		return true
	})
	attrs = append(attrs, h.wrapGroups(recordAttrs)...)

	lines := make([]attrLine, 0, len(attrs))
	collectAttrs("", attrs, &lines)

	var blocks []attrLine
	for _, line := range lines {
		text := formatValue(line.value)
		if strings.Contains(text, "\n") {
			blocks = append(blocks, line)
			continue
		}

		out.WriteByte(' ')
		h.writeColored(&out, colorDim, line.key)
		out.WriteByte('=')
		h.writeInlineValue(&out, line.key, text)
	}
	out.WriteByte('\n')

	for _, block := range blocks {
		out.WriteString("    ")
		h.writeColored(&out, colorDim, block.key)
		out.WriteString(":\n")

		text := strings.TrimRight(formatValue(block.value), "\n")
		for _, line := range strings.Split(text, "\n") {
			out.WriteString("        ")
			h.writeLineValue(&out, block.key, line)
			out.WriteByte('\n')
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	_, err := io.WriteString(h.w, out.String())
	return err
}

func (h *handler) writeHeader(out *strings.Builder, record slog.Record) {
	if !record.Time.IsZero() {
		h.writeColored(out, colorDim, record.Time.Format("15:04:05.000"))
		out.WriteByte(' ')
	}

	level := record.Level
	h.writeColored(out, levelColor(level), fmt.Sprintf("%-5s", level.String()))
	out.WriteByte(' ')
	out.WriteString(record.Message)
}

func (h *handler) writeInlineValue(out *strings.Builder, key, text string) {
	if key == "error" {
		h.writeColored(out, colorRed, quoteIfNeeded(text))
		return
	}

	out.WriteString(quoteIfNeeded(text))
}

func (h *handler) writeLineValue(out *strings.Builder, key, text string) {
	if key == "error" {
		h.writeColored(out, colorRed, text)
		return
	}

	out.WriteString(text)
}

func (h *handler) writeColored(out *strings.Builder, color, text string) {
	if !h.color {
		out.WriteString(text)
		return
	}

	out.WriteString(color)
	out.WriteString(text)
	out.WriteString(colorReset)
}

func (h *handler) wrapGroups(attrs []slog.Attr) []slog.Attr {
	if len(h.groups) == 0 || len(attrs) == 0 {
		return attrs
	}

	for i := len(h.groups) - 1; i >= 0; i-- {
		attrs = []slog.Attr{{
			Key:   h.groups[i],
			Value: slog.GroupValue(attrs...),
		}}
	}

	return attrs
}

func collectAttrs(prefix string, attrs []slog.Attr, out *[]attrLine) {
	for _, attr := range attrs {
		value := attr.Value.Resolve()
		key := joinKey(prefix, attr.Key)

		if value.Kind() == slog.KindGroup {
			collectAttrs(key, value.Group(), out)
			continue
		}
		if key == "" {
			continue
		}

		*out = append(*out, attrLine{key: key, value: value})
	}
}

func joinKey(prefix, key string) string {
	switch {
	case prefix == "":
		return key
	case key == "":
		return prefix
	default:
		return prefix + "." + key
	}
}

func formatValue(value slog.Value) string {
	value = value.Resolve()

	switch value.Kind() {
	case slog.KindString:
		return value.String()
	case slog.KindInt64:
		return strconv.FormatInt(value.Int64(), 10)
	case slog.KindUint64:
		return strconv.FormatUint(value.Uint64(), 10)
	case slog.KindFloat64:
		return strconv.FormatFloat(value.Float64(), 'g', -1, 64)
	case slog.KindBool:
		return strconv.FormatBool(value.Bool())
	case slog.KindDuration:
		return value.Duration().String()
	case slog.KindTime:
		return value.Time().Format(time.RFC3339Nano)
	case slog.KindAny:
		switch v := value.Any().(type) {
		case error:
			return v.Error()
		case fmt.Stringer:
			return v.String()
		default:
			return fmt.Sprint(v)
		}
	default:
		return fmt.Sprint(value.Any())
	}
}

func quoteIfNeeded(text string) string {
	if text == "" || strings.ContainsAny(text, " \t\r\n\"=") {
		return strconv.Quote(text)
	}

	return text
}

func levelColor(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return colorRed
	case level >= slog.LevelWarn:
		return colorYellow
	case level >= slog.LevelInfo:
		return colorGreen
	default:
		return colorCyan
	}
}
