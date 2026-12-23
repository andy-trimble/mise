// Package logging sets up structured logs for mise serve: the logger, the
// request ID that ties one request's lines together, and a Store wrapper that
// times database calls.
package logging

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"time"
)

var levels = map[string]slog.Level{
	"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError,
}

// New returns a logger writing to w: text on a terminal, otherwise JSON.
// MISE_LOG_FORMAT (json or text) and MISE_LOG_LEVEL (debug, info, warn or
// error; default info) override that. A value it doesn't know is logged and
// ignored, so a typo can't stop the app.
func New(w io.Writer, terminal bool, getenv func(string) string) *slog.Logger {
	type badSetting struct{ name, value, using string }
	var bad []badSetting

	level := slog.LevelInfo
	if v := getenv("MISE_LOG_LEVEL"); v != "" {
		if l, ok := levels[strings.ToLower(v)]; ok {
			level = l
		} else {
			bad = append(bad, badSetting{"MISE_LOG_LEVEL", v, "info"})
		}
	}
	format := "json"
	if terminal {
		format = "text"
	}
	if v := getenv("MISE_LOG_FORMAT"); v != "" {
		if f := strings.ToLower(v); f == "json" || f == "text" {
			format = f
		} else {
			bad = append(bad, badSetting{"MISE_LOG_FORMAT", v, format})
		}
	}

	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewJSONHandler(w, opts)
	if format == "text" {
		h = slog.NewTextHandler(w, opts)
	}
	l := slog.New(handler{h})
	for _, b := range bad {
		l.Warn("unknown log setting", "name", b.name, "value", b.value, "using", b.using)
	}
	return l
}

// handler adds the context's request ID to every record.
type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r = r.Clone()
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(as []slog.Attr) slog.Handler { return handler{h.Handler.WithAttrs(as)} }
func (h handler) WithGroup(name string) slog.Handler    { return handler{h.Handler.WithGroup(name)} }

type (
	requestIDKey struct{}
	quietKey     struct{}
)

// WithRequestID returns a context whose log lines carry id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the context's request ID, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// Quiet returns a context whose successful database calls aren't logged, for
// health probes. Failures still are.
func Quiet(ctx context.Context) context.Context {
	return context.WithValue(ctx, quietKey{}, true)
}

func isQuiet(ctx context.Context) bool { return ctx.Value(quietKey{}) != nil }

// Millis is d in milliseconds, the unit of every duration_ms field.
func Millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
