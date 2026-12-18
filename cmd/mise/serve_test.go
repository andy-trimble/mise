package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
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

	re := regexp.MustCompile(`serving on (http://127\.0\.0\.1:\d+)`)
	var base string
	for deadline := time.Now().Add(5 * time.Second); base == ""; time.Sleep(10 * time.Millisecond) {
		if m := re.FindStringSubmatch(out.String()); m != nil {
			base = m[1]
		} else if time.Now().After(deadline) {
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
}

func TestServe_BadArgs(t *testing.T) {
	c := newCLI(t)
	if _, _, code := c.run("serve", "extra"); code != 2 {
		t.Errorf("serve extra: exit %d", code)
	}
}
