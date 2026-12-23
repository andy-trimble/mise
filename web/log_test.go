package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/andy-trimble/mise/inventory"
)

// events returns the log lines written since the last call, parsed.
func (a *app) events() []map[string]any {
	a.t.Helper()
	var out []map[string]any
	for line := range strings.Lines(a.logs.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			a.t.Fatalf("not JSON: %q", line)
		}
		out = append(out, m)
	}
	a.logs.Reset()
	return out
}

func withMsg(evs []map[string]any, msg string) []map[string]any {
	var out []map[string]any
	for _, e := range evs {
		if e["msg"] == msg {
			out = append(out, e)
		}
	}
	return out
}

// one returns the only event with that message.
func one(t *testing.T, evs []map[string]any, msg string) map[string]any {
	t.Helper()
	got := withMsg(evs, msg)
	if len(got) != 1 {
		t.Fatalf("%d %q events in %v", len(got), msg, evs)
	}
	return got[0]
}

func wantLevel(t *testing.T, e map[string]any, level string) {
	t.Helper()
	if e["level"] != level {
		t.Errorf("%v: level %v, want %s", e, e["level"], level)
	}
}

func TestLog_Made(t *testing.T) {
	a := newApp(t)
	w := a.post("/made", url.Values{"product": {"beef-stock"}})
	evs := a.events()

	c := one(t, evs, "inventory changed")
	wantLevel(t, c, "INFO")
	delta, _ := c["delta"].(map[string]any)
	if c["action"] != "made" || c["description"] != "made beef stock (16 cups)" || delta["beef-stock"] != 16.0 || delta["onion"] != -2.0 {
		t.Errorf("change: %v", c)
	}
	if id, _ := c["entry_id"].(float64); id == 0 {
		t.Errorf("entry_id: %v", c)
	}
	if ws, _ := c["warnings"].([]any); len(ws) == 0 {
		t.Errorf("warnings: %v", c)
	}
	z := one(t, evs, "below zero")
	wantLevel(t, z, "WARN")
	if z["item"] != "onion" || z["on_hand"] != -1.0 {
		t.Errorf("below zero: %v", z)
	}
	r := one(t, evs, "request")
	wantLevel(t, r, "INFO")
	if r["method"] != "POST" || r["path"] != "/made" || r["status"] != 303.0 || r["client_ip"] != "192.0.2.1" {
		t.Errorf("request: %v", r)
	}
	for _, k := range []string{"bytes", "duration_ms", "user_agent"} {
		if _, ok := r[k]; !ok {
			t.Errorf("request has no %s: %v", k, r)
		}
	}
	if len(withMsg(evs, "db call")) == 0 {
		t.Error("no db calls logged")
	}
	id := w.Header().Get("X-Request-ID")
	if len(id) != 8 {
		t.Errorf("X-Request-ID = %q", id)
	}
	for _, e := range evs {
		if e["request_id"] != id {
			t.Errorf("request_id isn't %s: %v", id, e)
		}
	}
}

func TestLog_Undo(t *testing.T) {
	a := newApp(t)
	a.post("/set", url.Values{"item": {"onion"}, "amount": {"9"}})
	set := one(t, a.events(), "inventory changed")
	a.post("/undo", nil)
	undo := one(t, a.events(), "inventory changed")
	delta, _ := undo["delta"].(map[string]any)
	if undo["action"] != "undo" || undo["entry_id"] != set["entry_id"] || delta["onion"] != -8.0 {
		t.Errorf("undo: %v after %v", undo, set)
	}
}

func TestLog_NoChange(t *testing.T) {
	a := newApp(t)
	a.post("/herb", url.Values{"herb": {"thyme"}, "have": {"1"}})
	evs := a.events()
	e := one(t, evs, "no change")
	wantLevel(t, e, "INFO")
	if e["action"] != "herb" || e["description"] != "already have thyme" {
		t.Errorf("no change: %v", e)
	}
	if len(withMsg(evs, "inventory changed")) != 0 {
		t.Error("logged a change")
	}
}

func TestLog_Rejected(t *testing.T) {
	a := newApp(t)
	typed := `x","level":"ERROR` + "\n" + strings.Repeat("a", 200)
	a.post("/set", url.Values{"item": {"onion"}, "amount": {typed}, "other": {"no"}})
	e := one(t, a.events(), "change rejected")
	wantLevel(t, e, "WARN")
	in, _ := e["input"].(map[string]any)
	got, _ := in["amount"].(string)
	if !strings.HasPrefix(got, "x\",\"level\":\"ERROR\naaa") || !strings.HasSuffix(got, "…") || utf8.RuneCountInString(got) > 101 {
		t.Errorf("input.amount = %q", got)
	}
	reason, _ := e["reason"].(string)
	if e["action"] != "set" || in["item"] != "onion" || len(in) != 2 || !strings.Contains(reason, "not a number") {
		t.Errorf("rejected: %v", e)
	}

	for range 20 {
		a.post("/undo", nil)
	}
	a.events()
	a.post("/undo", nil)
	if e := one(t, a.events(), "change rejected"); e["reason"] != "nothing to undo" {
		t.Errorf("undo: %v", e)
	}
}

func TestLog_ActionFailed(t *testing.T) {
	a := newApp(t)
	a.st.Close()
	w := a.post("/set", url.Values{"item": {"onion"}, "amount": {"2"}})
	e := one(t, a.events(), "action failed")
	wantLevel(t, e, "ERROR")
	if e["action"] != "set" || e["error"] == nil {
		t.Errorf("action failed: %v", e)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(a.flash)
	want := "Something went wrong — check the server log (request " + w.Header().Get("X-Request-ID") + ")."
	if f := takeFlash(httptest.NewRecorder(), r); f == nil || f.Lines[0] != want {
		t.Errorf("banner %+v, want %q", f, want)
	}

	w = a.do(httptest.NewRequest("GET", "/", nil))
	wantLevel(t, one(t, a.events(), "page failed"), "ERROR")
	want = "Something went wrong — check the server log (request " + w.Header().Get("X-Request-ID") + ")."
	if w.Code != 500 || strings.TrimSpace(w.Body.String()) != want {
		t.Errorf("GET /: %d %q", w.Code, w.Body.String())
	}
}

func TestLog_RequestLevels(t *testing.T) {
	a := newApp(t)
	check := func(r *http.Request, status float64, level string) {
		t.Helper()
		a.do(r)
		e := one(t, a.events(), "request")
		wantLevel(t, e, level)
		if e["status"] != status {
			t.Errorf("status: %v, want %v", e, status)
		}
	}
	check(httptest.NewRequest("GET", "/", nil), 200, "INFO")
	check(httptest.NewRequest("HEAD", "/", nil), 200, "DEBUG")
	check(httptest.NewRequest("GET", "/static/style.css", nil), 200, "DEBUG")
	check(httptest.NewRequest("GET", "/nope", nil), 404, "INFO")
	cross := httptest.NewRequest("POST", "/set", nil)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	check(cross, 403, "WARN")
	a.st.Close()
	check(httptest.NewRequest("HEAD", "/", nil), 500, "ERROR")
}

func TestLog_Healthz(t *testing.T) {
	a := newApp(t)
	a.get("/healthz")
	if evs := a.events(); len(evs) != 0 {
		t.Errorf("healthy probe logged %v", evs)
	}
	failed := func(name string) {
		t.Helper()
		evs := a.events()
		wantLevel(t, one(t, evs, "health check failed"), "ERROR")
		r := one(t, evs, "request")
		wantLevel(t, r, "ERROR")
		if r["status"] != 503.0 {
			t.Errorf("%s: %v", name, r)
		}
	}
	// A probe that times out cancels its request; that still has to show.
	a.do(cancelled("/healthz"))
	failed("timed out")
	a.st.Close()
	a.get("/healthz")
	failed("database closed")
}

func cancelled(path string) *http.Request {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return httptest.NewRequest("GET", path, nil).WithContext(ctx)
}

func TestLog_ClientGone(t *testing.T) {
	a := newApp(t)
	a.do(cancelled("/"))
	evs := a.events()
	wantLevel(t, one(t, evs, "page failed"), "DEBUG")
	wantLevel(t, one(t, evs, "request"), "INFO")
	for _, e := range evs {
		if e["level"] == "ERROR" {
			t.Errorf("client leaving logged as an error: %v", e)
		}
	}
}

func TestLog_Panic(t *testing.T) {
	a := newApp(t)
	serve := func(fn http.HandlerFunc) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		(&handler{svc: a.svc, log: a.logger}).logRequests(fn).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		return w
	}
	for _, c := range []struct {
		name string
		fn   http.HandlerFunc
		want int
	}{
		{"before writing", func(http.ResponseWriter, *http.Request) { panic("boom") }, 500},
		{"after writing", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "part"); panic("boom") }, 200},
	} {
		w := serve(c.fn)
		evs := a.events()
		e := one(t, evs, "panic")
		wantLevel(t, e, "ERROR")
		stack, _ := e["stack"].(string)
		if e["error"] != "boom" || !strings.Contains(stack, "log_test.go") {
			t.Errorf("%s: %v", c.name, e)
		}
		if r := one(t, evs, "request"); w.Code != c.want || r["status"] != float64(c.want) {
			t.Errorf("%s: sent %d, logged %v, want %d", c.name, w.Code, r["status"], c.want)
		}
	}

	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Errorf("recovered %v, want ErrAbortHandler", v)
		}
	}()
	serve(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
}

func TestClientIP(t *testing.T) {
	for _, c := range []struct{ forwarded, remote, want string }{
		{"1.2.3.4, 192.168.1.20", "10.0.0.5:99", "192.168.1.20"},
		{"", "[::1]:5000", "::1"},
		{"", "10.0.0.5:99", "10.0.0.5"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("clientIP(%q, %q) = %q, want %q", c.forwarded, c.remote, got, c.want)
		}
	}
}

func TestLog_NoCookies(t *testing.T) {
	a := newApp(t)
	a.post("/set", url.Values{"item": {"onion"}, "amount": {"4"}})
	if a.flash == nil {
		t.Fatal("no flash cookie")
	}
	value := a.flash.Value
	a.get("/")
	if strings.Contains(a.logs.String(), value) {
		t.Error("cookie value is in the log")
	}
}

// leaveAfterApply cancels the request the moment its change is saved.
type leaveAfterApply struct {
	inventory.Store
	leave context.CancelFunc
}

func (s leaveAfterApply) Apply(ctx context.Context, k inventory.EntryKind, desc string, d []inventory.Qty) (inventory.LogEntry, error) {
	defer s.leave()
	return s.Store.Apply(ctx, k, desc, d)
}

func TestLog_SavedAfterClientLeft(t *testing.T) {
	a := newApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	a.svc.Store = leaveAfterApply{a.svc.Store, cancel}
	r := httptest.NewRequest("POST", "/cooked", strings.NewReader("recipe=risotto")).WithContext(ctx)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	a.do(r)
	if e := one(t, a.events(), "inventory changed"); e["description"] != "cooked risotto" {
		t.Errorf("change: %v", e)
	}
}
