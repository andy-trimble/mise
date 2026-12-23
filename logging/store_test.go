package logging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

// fakeStore answers Items with fixed results; other methods aren't used.
type fakeStore struct {
	inventory.Store
	items []inventory.Item
	err   error
}

func (f fakeStore) Items(context.Context) ([]inventory.Item, error) { return f.items, f.err }

func TestStore_LogsCalls(t *testing.T) {
	var b bytes.Buffer
	l := New(&b, false, env("MISE_LOG_LEVEL", "debug"))
	s := WrapStore(fakeStore{items: []inventory.Item{{Name: "onion"}}}, l)
	items, err := s.Items(WithRequestID(context.Background(), "abc"))
	if err != nil || len(items) != 1 || items[0].Name != "onion" {
		t.Fatalf("Items = %v, %v", items, err)
	}
	lines := decode(t, &b)
	if len(lines) != 1 {
		t.Fatalf("lines: %v", lines)
	}
	m := lines[0]
	_, isNum := m["duration_ms"].(float64)
	_, hasErr := m["error"]
	if m["msg"] != "db call" || m["level"] != "DEBUG" || m["op"] != "Items" || m["request_id"] != "abc" || !isNum || hasErr {
		t.Errorf("line: %v", m)
	}
}

func TestStore_Levels(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, c := range []struct {
		name string
		ctx  context.Context
		err  error
		want string
	}{
		{"plain", context.Background(), errors.New("disk I/O error"), "ERROR"},
		{"not found", context.Background(), fmt.Errorf("%w: unknown item", inventory.ErrNotFound), "DEBUG"},
		{"nothing to undo", context.Background(), inventory.ErrNothingToUndo, "DEBUG"},
		{"client gone", cancelled, errors.New("interrupted (9)"), "DEBUG"},
	} {
		var b bytes.Buffer
		s := WrapStore(fakeStore{err: c.err}, New(&b, false, env("MISE_LOG_LEVEL", "debug")))
		if _, err := s.Items(c.ctx); err != c.err {
			t.Errorf("%s: returned %v", c.name, err)
		}
		if m := decode(t, &b)[0]; m["level"] != c.want || m["error"] != c.err.Error() {
			t.Errorf("%s: %v", c.name, m)
		}
	}
}

func TestStore_Quiet(t *testing.T) {
	var b bytes.Buffer
	l := New(&b, false, env("MISE_LOG_LEVEL", "debug"))
	ctx := Quiet(context.Background())
	WrapStore(fakeStore{}, l).Items(ctx)
	if b.Len() != 0 {
		t.Errorf("quiet success logged %q", b.String())
	}
	WrapStore(fakeStore{err: errors.New("boom")}, l).Items(ctx)
	if lines := decode(t, &b); len(lines) != 1 || lines[0]["level"] != "ERROR" {
		t.Errorf("quiet failure: %v", lines)
	}
}
