package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/andy-trimble/mise/logging"
	"github.com/andy-trimble/mise/web"
)

const defaultAddr = "127.0.0.1:8080"

// serveAddr picks the listen address: --addr, then MISE_ADDR, then the default.
func serveAddr(flagVal string, getenv func(string) string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := getenv("MISE_ADDR"); v != "" {
		return v
	}
	return defaultAddr
}

// cmdServe runs the web app until SIGINT, SIGTERM or the context is cancelled,
// then lets requests in flight finish (up to 10 s) before returning.
func cmdServe(e *env, args []string) error {
	fs := newFlags("serve")
	addr := fs.String("addr", "", "")
	if _, err := parse(fs, args, 0, "no arguments besides --addr"); err != nil {
		return err
	}
	if e.schemaFrom != e.schemaTo {
		e.log.Info("schema upgraded", "from", e.schemaFrom, "to", e.schemaTo)
	}
	e.svc.Store = logging.WrapStore(e.svc.Store, e.log)
	ln, err := net.Listen("tcp", serveAddr(*addr, e.getenv))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           web.NewHandler(e.svc, e.log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(e.log.Handler(), slog.LevelWarn),
	}
	ctx, stop := signal.NotifyContext(e.ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	e.log.Info("starting", "version", version, "go_version", runtime.Version(),
		"address", "http://"+ln.Addr().String(), "database", e.dbPath, "schema_version", e.schemaTo)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	e.log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return fmt.Errorf("shutting down: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	e.log.Info("stopped")
	return nil
}
