package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/logging"
)

// statusRecorder notes what was sent, for the request log line.
type statusRecorder struct {
	http.ResponseWriter
	code  int // 0 until a status is sent
	bytes int64
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.code == 0 {
		s.code = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// logRequests gives each request an ID, logs it once it's done and turns a
// panic into a 500. Successful health checks aren't logged, so probe traffic
// doesn't fill the log.
func (h *handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := newRequestID()
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(logging.WithRequestID(r.Context(), id))
		rec := &statusRecorder{ResponseWriter: w}
		h.recoverPanics(rec, r, next)
		if rec.code == 0 {
			rec.code = http.StatusOK
		}
		if isHealthz(r) && rec.code == http.StatusOK {
			return
		}
		h.log.LogAttrs(r.Context(), requestLevel(r, rec.code), "request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.code),
			slog.Int64("bytes", rec.bytes),
			slog.Float64("duration_ms", logging.Millis(time.Since(start))),
			slog.String("client_ip", clientIP(r)),
			slog.String("user_agent", r.UserAgent()))
	})
}

func (h *handler) recoverPanics(rec *statusRecorder, r *http.Request, next http.Handler) {
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		if v == http.ErrAbortHandler { // net/http's way to drop a connection, not a fault
			panic(v)
		}
		h.log.ErrorContext(r.Context(), "panic", "error", fmt.Sprint(v), "stack", string(debug.Stack()))
		if rec.code == 0 {
			http.Error(rec, wentWrong(r), http.StatusInternalServerError)
		}
	}()
	next.ServeHTTP(rec, r)
}

func requestLevel(r *http.Request, code int) slog.Level {
	switch {
	case clientGone(r):
		return slog.LevelInfo
	case code >= 500:
		return slog.LevelError
	case code == http.StatusForbidden: // only cross-site posts are refused
		return slog.LevelWarn
	case r.Method == http.MethodHead, strings.HasPrefix(r.URL.Path, "/static/"):
		return slog.LevelDebug // the homepage's site check, and page assets
	}
	return slog.LevelInfo
}

func isHealthz(r *http.Request) bool { return r.URL.Path == "/healthz" }

// clientGone reports whether the browser stopped waiting, which makes a failure
// its doing rather than ours. A health probe that gives up is different: it
// means we were too slow.
func clientGone(r *http.Request) bool {
	return errors.Is(r.Context().Err(), context.Canceled) && !isHealthz(r)
}

func newRequestID() string {
	var b [4]byte
	rand.Read(b[:]) // never fails
	return hex.EncodeToString(b[:])
}

// clientIP is the address the ingress saw (the last one in X-Forwarded-For),
// else the connection's. A client can fake it, so it's only for reading logs.
func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(f[strings.LastIndex(f, ",")+1:])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// wentWrong is what the user sees for a fault, with the ID to search for.
func wentWrong(r *http.Request) string {
	return fmt.Sprintf("Something went wrong — check the server log (request %s).", logging.RequestID(r.Context()))
}

// logFailure logs a fault, or notes it at debug if the browser had left.
func (h *handler) logFailure(r *http.Request, msg string, err error, attrs ...slog.Attr) {
	level := slog.LevelError
	if clientGone(r) {
		level = slog.LevelDebug
	}
	h.log.LogAttrs(r.Context(), level, msg, append(attrs, slog.Any("error", err))...)
}

// logChange logs a successful action and anything it left below zero.
func (h *handler) logChange(r *http.Request, action string, res inventory.Result) {
	ctx, e := r.Context(), res.Entry
	if e.ID == 0 { // nothing was written, e.g. "already have thyme"
		h.log.InfoContext(ctx, "no change", "action", action, "description", e.Description)
		return
	}
	delta := map[string]float64{}
	for _, q := range e.Deltas {
		delta[q.Item] += q.Amount
	}
	attrs := []slog.Attr{slog.String("action", action), slog.Int64("entry_id", e.ID),
		slog.String("description", e.Description), slog.Any("delta", delta)}
	if len(res.Warnings) > 0 {
		attrs = append(attrs, slog.Any("warnings", res.Warnings))
	}
	h.log.LogAttrs(ctx, slog.LevelInfo, "inventory changed", attrs...)
	for _, q := range res.BelowZero {
		h.log.WarnContext(ctx, "below zero", "item", q.Item, "on_hand", q.Amount)
	}
}

// formFields are the fields the page's forms send; nothing else is logged.
var formFields = []string{"product", "yield", "recipe", "item", "amount", "herb", "have"}

// logRejected logs input the user has to correct, with what they sent.
func (h *handler) logRejected(r *http.Request, action, reason string) {
	input := map[string]string{}
	for _, f := range formFields {
		if r.Form.Has(f) {
			input[f] = shorten(r.Form.Get(f), 100)
		}
	}
	h.log.WarnContext(r.Context(), "change rejected", "action", action, "reason", shorten(reason, 300), "input", input)
}

// shorten cuts s to n characters, marking the cut.
func shorten(s string, n int) string {
	if rs := []rune(s); len(rs) > n {
		return string(rs[:n]) + "…"
	}
	return s
}
