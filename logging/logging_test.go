package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func env(kv ...string) func(string) string {
	return func(k string) string {
		for i := 0; i < len(kv); i += 2 {
			if kv[i] == k {
				return kv[i+1]
			}
		}
		return ""
	}
}

// decode parses every line as JSON, failing the test on any that isn't.
func decode(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(b.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		out = append(out, m)
	}
	return out
}

func TestNew_Format(t *testing.T) {
	for _, c := range []struct {
		terminal bool
		format   string
		wantJSON bool
	}{
		{false, "", true}, {true, "", false}, {false, "text", false}, {true, "json", true},
	} {
		var b bytes.Buffer
		New(&b, c.terminal, env("MISE_LOG_FORMAT", c.format)).Info("hello")
		if got := json.Valid(b.Bytes()); got != c.wantJSON || !strings.Contains(b.String(), "hello") {
			t.Errorf("terminal=%v format=%q: %q", c.terminal, c.format, b.String())
		}
	}
}

func TestNew_Level(t *testing.T) {
	for _, c := range []struct {
		level               string
		wantDebug, wantInfo bool
	}{
		{"", false, true}, {"debug", true, true}, {"WARN", false, false},
	} {
		var b bytes.Buffer
		l := New(&b, false, env("MISE_LOG_LEVEL", c.level))
		l.Debug("dbg")
		l.Info("inf")
		if got := strings.Contains(b.String(), "dbg"); got != c.wantDebug {
			t.Errorf("level %q: debug written = %v", c.level, got)
		}
		if got := strings.Contains(b.String(), "inf"); got != c.wantInfo {
			t.Errorf("level %q: info written = %v", c.level, got)
		}
	}
}

func TestNew_BadSettings(t *testing.T) {
	var b bytes.Buffer
	l := New(&b, false, env("MISE_LOG_LEVEL", "loud", "MISE_LOG_FORMAT", "xml"))
	l.Debug("dropped")
	l.Info("kept")
	lines := decode(t, &b)
	if len(lines) != 3 || lines[2]["msg"] != "kept" {
		t.Fatalf("lines: %v", lines)
	}
	want := map[string][2]string{"MISE_LOG_LEVEL": {"loud", "info"}, "MISE_LOG_FORMAT": {"xml", "json"}}
	for _, m := range lines[:2] {
		w := want[m["name"].(string)]
		if m["msg"] != "unknown log setting" || m["level"] != "WARN" || m["value"] != w[0] || m["using"] != w[1] {
			t.Errorf("warning: %v", m)
		}
		delete(want, m["name"].(string))
	}
	if len(want) != 0 {
		t.Errorf("no warning for %v", want)
	}
}

func TestRequestID(t *testing.T) {
	var b bytes.Buffer
	l := New(&b, false, env())
	ctx := WithRequestID(context.Background(), "abc")
	l.InfoContext(ctx, "one")
	l.With("a", 1).InfoContext(ctx, "two")
	l.InfoContext(context.Background(), "three")
	lines := decode(t, &b)
	if lines[0]["request_id"] != "abc" || lines[1]["request_id"] != "abc" {
		t.Errorf("request_id missing: %v", lines)
	}
	if _, ok := lines[2]["request_id"]; ok {
		t.Errorf("unexpected request_id: %v", lines[2])
	}
	if RequestID(ctx) != "abc" || RequestID(context.Background()) != "" {
		t.Error("RequestID")
	}
}

func TestMillis(t *testing.T) {
	if got := Millis(1500 * time.Microsecond); got != 1.5 {
		t.Errorf("Millis = %v", got)
	}
}
