package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestServeAddr(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "MISE_ADDR" {
				return v
			}
			return ""
		}
	}
	cases := []struct{ flag, env, want string }{
		{"", "", "127.0.0.1:8080"},
		{"", ":9000", ":9000"},
		{":7000", ":9000", ":7000"},
	}
	for _, c := range cases {
		if got := serveAddr(c.flag, env(c.env)); got != c.want {
			t.Errorf("serveAddr(%q, %q) = %q, want %q", c.flag, c.env, got, c.want)
		}
	}
}

// syncBuffer is a bytes.Buffer safe for the server's goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// logLines parses mise serve's output, failing the test on a line that isn't JSON.
func logLines(t *testing.T, out string) []map[string]any {
	t.Helper()
	var ls []map[string]any
	for line := range strings.Lines(out) {
		if !strings.HasSuffix(line, "\n") {
			break // still being written
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		ls = append(ls, m)
	}
	return ls
}

func TestServe_Shutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errb syncBuffer
	db := filepath.Join(t.TempDir(), "m.db")
	done := make(chan int, 1)
	go func() {
		done <- runContext(ctx, []string{"--db", db, "serve", "--addr", "127.0.0.1:0"}, &out, &errb,
			func(string) string { return "" })
	}()

	var base string
	for deadline := time.Now().Add(5 * time.Second); base == ""; time.Sleep(10 * time.Millisecond) {
		for _, l := range logLines(t, out.String()) {
			if l["msg"] == "starting" {
				base, _ = l["address"].(string)
				if l["version"] != "dev" || l["go_version"] != runtime.Version() || l["database"] != db || l["schema_version"] == nil {
					t.Errorf("starting: %v", l)
				}
			}
		}
		if base == "" && time.Now().After(deadline) {
			t.Fatalf("server didn't start: %q %q", out.String(), errb.String())
		}
	}
	resp, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "ok\n" {
		t.Errorf("healthz: %d %q", resp.StatusCode, body)
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit %d, stderr %q", code, errb.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve didn't stop")
	}
	lines := logLines(t, out.String())
	if up := lines[0]; up["msg"] != "schema upgraded" || up["from"] != 0.0 || up["to"] == nil {
		t.Errorf("first line: %v", up)
	}
	if n := len(lines); lines[n-2]["msg"] != "shutting down" || lines[n-1]["msg"] != "stopped" {
		t.Errorf("last lines: %v", lines[n-2:])
	}
}

// When serve can't run, the reason is a log event like any other, so it can be
// found where the rest of the log goes. Other commands still print it.
func TestServe_FailureLogged(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	unopenable := &cli{t: t, db: t.TempDir()}
	for _, c := range []struct {
		name string
		cli  *cli
		addr string
	}{
		{"database is a directory", unopenable, "127.0.0.1:0"},
		{"port in use", newCLI(t), ln.Addr().String()},
	} {
		out, errs, code := c.cli.run("serve", "--addr", c.addr)
		lines := logLines(t, out)
		if code != 1 || errs != "" || len(lines) == 0 {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", c.name, code, out, errs)
		}
		if l := lines[len(lines)-1]; l["msg"] != "serve failed" || l["level"] != "ERROR" || l["error"] == nil {
			t.Errorf("%s: %v", c.name, l)
		}
	}
	if _, errs, code := unopenable.run("status"); code != 1 || !strings.HasPrefix(errs, "mise: opening ") {
		t.Errorf("status: exit %d, stderr %q", code, errs)
	}
}

func TestServe_BadArgs(t *testing.T) {
	c := newCLI(t)
	if _, errs, code := c.run("serve", "extra"); code != 2 || !strings.Contains(errs, "no arguments besides --addr") {
		t.Errorf("serve extra: exit %d, stderr %q", code, errs)
	}
}
