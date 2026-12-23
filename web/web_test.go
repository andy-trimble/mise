package web

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/inventory/sqlite"
	"github.com/andy-trimble/mise/logging"
)

type app struct {
	t     *testing.T
	svc   *inventory.Service
	st    *sqlite.Store
	h     http.Handler
	flash *http.Cookie

	logger *slog.Logger
	logs   *bytes.Buffer // JSON lines, debug and up; setup isn't in it
}

// newApp opens a temp database set up like the README example: beef needs a
// batch, demi is ready after it, and the herbs are on hand.
func newApp(t *testing.T) *app {
	t.Helper()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := &inventory.Service{Store: st}
	ctx := context.Background()
	mp := func(n float64) []inventory.Qty {
		return []inventory.Qty{{Item: "onion", Amount: n}, {Item: "carrot", Amount: n}, {Item: "celery", Amount: n}}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(svc.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: mp(2)}))
	must(svc.SetBatchDef(ctx, inventory.BatchDef{Product: "chicken-stock", Yield: 16, Inputs: mp(2)}))
	must(svc.SetMin(ctx, "beef", 8))
	must(svc.SetMin(ctx, "chicken", 8))
	_, err = svc.AddRecipe(ctx, "risotto", "chicken", 2, 1)
	must(err)
	for _, kv := range []struct {
		item string
		n    float64
	}{{"beef", 6}, {"chicken", 14}, {"demi", 3}, {"onion", 1}, {"carrot", 6}, {"celery", 6}} {
		_, err := svc.Set(ctx, kv.item, kv.n)
		must(err)
	}
	_, err = svc.Have(ctx, "parsley")
	must(err)
	_, err = svc.Have(ctx, "thyme")
	must(err)
	logs := &bytes.Buffer{}
	logger := logging.New(logs, false, func(k string) string {
		return map[string]string{"MISE_LOG_LEVEL": "debug"}[k]
	})
	svc.Store = logging.WrapStore(st, logger)
	return &app{t: t, svc: svc, st: st, h: NewHandler(svc, logger), logger: logger, logs: logs}
}

func (a *app) do(r *http.Request) *httptest.ResponseRecorder {
	a.t.Helper()
	if a.flash != nil {
		r.AddCookie(a.flash)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == flashCookie {
			if c.MaxAge < 0 {
				a.flash = nil
			} else {
				a.flash = c
			}
		}
	}
	return w
}

func (a *app) get(path string) (int, string) {
	a.t.Helper()
	w := a.do(httptest.NewRequest("GET", path, nil))
	return w.Code, w.Body.String()
}

func (a *app) post(path string, form url.Values) *httptest.ResponseRecorder {
	a.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return a.do(r)
}

// act posts and follows the redirect, returning the page.
func (a *app) act(path string, form url.Values) string {
	a.t.Helper()
	w := a.post(path, form)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		a.t.Fatalf("POST %s: %d %q", path, w.Code, w.Header().Get("Location"))
	}
	_, body := a.get("/")
	return body
}

func (a *app) onHand(name string) float64 {
	a.t.Helper()
	items, err := a.st.Items(context.Background())
	if err != nil {
		a.t.Fatal(err)
	}
	for _, it := range items {
		if it.Name == name {
			return it.OnHand
		}
	}
	a.t.Fatalf("no item %q", name)
	return 0
}

func wantIn(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("page is missing %q", w)
		}
	}
}

func TestWeb_Page(t *testing.T) {
	a := newApp(t)
	code, body := a.get("/")
	if code != 200 {
		t.Fatalf("GET /: %d", code)
	}
	wantIn(t, body,
		"1 batch to make\u00a0· buy 1 onion",       // summary
		"Beef stock", "short", "need 1 more onion", // step card
		"beef stock", `value="6"`, "below minimum", // pantry
		"parsley", "risotto", // herbs, recipes
		"1 onion",            // shopping
		"have thyme", "Undo", // last change
		`/static/style.css?v=`, // hashed asset
	)
}

func TestWeb_MadeFlashOnce(t *testing.T) {
	a := newApp(t)
	body := a.act("/made", url.Values{"product": {"beef-stock"}})
	wantIn(t, body, "made beef stock (16 cups)", "onion is now -1")
	if got := a.onHand("beef-stock"); got != 22 {
		t.Errorf("beef = %v, want 22", got)
	}
	if _, again := a.get("/"); strings.Contains(again, `class="flash`) {
		t.Error("flash shown twice")
	}
}

func TestWeb_MadeYield(t *testing.T) {
	a := newApp(t)
	a.act("/made", url.Values{"product": {"beef-stock"}, "yield": {"12"}})
	if got := a.onHand("beef-stock"); got != 18 {
		t.Errorf("beef = %v, want 18", got)
	}
	body := a.act("/made", url.Values{"product": {"beef-stock"}, "yield": {"abc"}})
	wantIn(t, body, `not a number: &#34;abc&#34;`)
	if got := a.onHand("beef-stock"); got != 18 {
		t.Errorf("bad yield changed beef to %v", got)
	}
}

func TestWeb_Actions(t *testing.T) {
	a := newApp(t)
	wantIn(t, a.act("/cooked", url.Values{"recipe": {"risotto"}}), "cooked risotto")
	if got := a.onHand("chicken-stock"); got != 12 {
		t.Errorf("chicken = %v, want 12", got)
	}
	wantIn(t, a.act("/set", url.Values{"item": {"onion"}, "amount": {"4.5"}}), "set onion to 4.5")
	if got := a.onHand("onion"); got != 4.5 {
		t.Errorf("onion = %v", got)
	}
	wantIn(t, a.act("/set", url.Values{"item": {"onion"}, "amount": {"-1"}}), "amount can&#39;t be negative")
	wantIn(t, a.act("/herb", url.Values{"herb": {"thyme"}, "have": {"0"}}), "out of thyme")
	if got := a.onHand("thyme"); got != 0 {
		t.Errorf("thyme = %v", got)
	}
	wantIn(t, a.act("/cooked", url.Values{"recipe": {"soup"}}), "unknown recipe")
}

func TestWeb_Undo(t *testing.T) {
	a := newApp(t)
	a.act("/set", url.Values{"item": {"onion"}, "amount": {"9"}})
	wantIn(t, a.act("/undo", nil), "undid: set onion to 9")
	if got := a.onHand("onion"); got != 1 {
		t.Errorf("onion = %v after undo", got)
	}
}

func TestWeb_UndoNothing(t *testing.T) {
	a := newApp(t)
	for range 20 {
		a.post("/undo", nil)
	}
	wantIn(t, a.act("/undo", nil), "nothing to undo")
}

func TestWeb_CrossOriginRejected(t *testing.T) {
	a := newApp(t)
	r := httptest.NewRequest("POST", "/set", strings.NewReader("item=onion&amount=9"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://evil.example")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if w := a.do(r); w.Code != http.StatusForbidden {
		t.Errorf("cross-origin POST: %d", w.Code)
	}
	if got := a.onHand("onion"); got != 1 {
		t.Errorf("onion changed to %v", got)
	}
}

func TestWeb_Healthz(t *testing.T) {
	a := newApp(t)
	if code, _ := a.get("/healthz"); code != 200 {
		t.Errorf("healthz: %d", code)
	}
	a.st.Close()
	if code, _ := a.get("/healthz"); code != http.StatusServiceUnavailable {
		t.Errorf("healthz after close: %d", code)
	}
}

func TestWeb_StaticAndRouting(t *testing.T) {
	a := newApp(t)
	w := a.do(httptest.NewRequest("GET", "/static/style.css?v="+cssVersion, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "max-age") {
		t.Errorf("css: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	if code, _ := a.get("/nope"); code != 404 {
		t.Errorf("/nope: %d", code)
	}
	if code, _ := a.get("/made"); code != 405 {
		t.Errorf("GET /made: %d", code)
	}
}

// iOS uses only a PNG apple-touch-icon for a Home Screen bookmark (never the
// SVG favicon), and some versions ask for it at the root without reading the page.
func TestWeb_TouchIcon(t *testing.T) {
	a := newApp(t)
	_, body := a.get("/")
	wantIn(t, body,
		`<link rel="apple-touch-icon" href="/static/apple-touch-icon.png?v=`,
		`<meta name="apple-mobile-web-app-title" content="mise">`,
	)
	for _, p := range []string{
		"/static/apple-touch-icon.png?v=" + cssVersion,
		"/apple-touch-icon.png",
		"/apple-touch-icon-precomposed.png",
	} {
		w := a.do(httptest.NewRequest("GET", p, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Errorf("%s: %d %q", p, w.Code, w.Header().Get("Content-Type"))
		}
	}
}
