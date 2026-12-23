// Package web serves a small, phone-friendly page for the daily side of mise:
// what to make next, what's on hand, what to buy, and buttons for the changes
// you make in the kitchen. It uses inventory.Service and has no SQL.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/logging"
)

//go:embed templates/*.html static/*
var files embed.FS

const flashCookie = "mise_flash"

// cssVersion is a content hash put in asset URLs, so a new build is never
// served stale CSS from a browser cache.
var cssVersion = func() string {
	b, err := files.ReadFile("static/style.css")
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:4])
}()

var page = template.Must(template.New("page.html").ParseFS(files, "templates/page.html"))

type handler struct {
	svc *inventory.Service
	log *slog.Logger
}

// NewHandler returns the web app. Every POST from another site is refused.
// To log database calls too, wrap svc.Store with logging.WrapStore first.
func NewHandler(svc *inventory.Service, logger *slog.Logger) http.Handler {
	h := &handler{svc: svc, log: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.page)
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.Handle("GET /static/", staticHandler())
	// Some iOS versions fetch the Home Screen icon from the root without
	// reading the page's <link rel="apple-touch-icon">.
	mux.HandleFunc("GET /apple-touch-icon.png", touchIcon)
	mux.HandleFunc("GET /apple-touch-icon-precomposed.png", touchIcon)
	mux.HandleFunc("POST /made", h.action("made", h.made))
	mux.HandleFunc("POST /cooked", h.action("cooked", h.cooked))
	mux.HandleFunc("POST /set", h.action("set", h.set))
	mux.HandleFunc("POST /herb", h.action("herb", h.herb))
	mux.HandleFunc("POST /undo", h.action("undo", h.undo))
	return h.logRequests(http.NewCrossOriginProtection().Handler(mux))
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.StripPrefix("/static/", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == cssVersion {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

func touchIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, files, "static/apple-touch-icon.png")
}

func (h *handler) healthz(w http.ResponseWriter, r *http.Request) {
	if _, err := h.svc.Store.Items(logging.Quiet(r.Context())); err != nil {
		h.logFailure(r, "health check failed", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}

func (h *handler) page(w http.ResponseWriter, r *http.Request) {
	data, err := h.pageData(r.Context())
	if err != nil {
		h.logFailure(r, "page failed", err)
		http.Error(w, wentWrong(r), http.StatusInternalServerError)
		return
	}
	data.Flash = takeFlash(w, r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := page.Execute(w, data); err != nil {
		h.logFailure(r, "page failed", err)
	}
}

// flash is the one-shot banner shown after an action.
type flash struct {
	Kind  string   // ok, warn or error
	Lines []string // the first is the headline
}

func setFlash(w http.ResponseWriter, f flash) {
	b, _ := json.Marshal(f)
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: base64.RawURLEncoding.EncodeToString(b),
		Path: "/", MaxAge: 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// takeFlash reads the banner, if any, and clears it so a reload doesn't show it again.
func takeFlash(w http.ResponseWriter, r *http.Request) *flash {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	var f flash
	if err != nil || json.Unmarshal(b, &f) != nil || len(f.Lines) == 0 {
		return nil
	}
	return &f
}

// errBadInput marks a form value that never reached the service.
var errBadInput = errors.New("bad input")

// action runs fn, logs its outcome, puts it in the banner and redirects to the
// page (post/redirect/get), so a reload never repeats a change.
func (h *handler) action(name string, fn func(r *http.Request) (inventory.Result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var f flash
		if res, err := fn(r); err != nil {
			f = h.failed(r, name, err)
		} else {
			h.logChange(r, name, res)
			f = resultFlash(res)
		}
		setFlash(w, f)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

// failed logs an action's error and returns the banner for it: the reason if
// the user can fix it, otherwise a pointer to the log.
func (h *handler) failed(r *http.Request, action string, err error) flash {
	switch {
	case errors.Is(err, errBadInput), errors.Is(err, inventory.ErrInvalid), errors.Is(err, inventory.ErrNotFound),
		errors.Is(err, inventory.ErrNothingToUndo):
		msg := err.Error()
		for _, p := range []error{errBadInput, inventory.ErrInvalid, inventory.ErrNotFound} {
			msg = strings.TrimPrefix(msg, p.Error()+": ")
		}
		h.logRejected(r, action, msg)
		return flash{Kind: "error", Lines: []string{msg}}
	}
	h.logFailure(r, "action failed", err, slog.String("action", action))
	return flash{Kind: "error", Lines: []string{wentWrong(r)}}
}

func resultFlash(r inventory.Result) flash {
	f := flash{Kind: "ok", Lines: []string{r.Entry.Description}}
	if len(r.Warnings) > 0 {
		f.Kind = "warn"
		f.Lines = append(f.Lines, r.Warnings...)
	}
	return f
}

func amount(r *http.Request, field string) (float64, error) {
	s := strings.TrimSpace(r.FormValue(field))
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("%w: not a number: %q", errBadInput, s)
	}
	return n, nil
}

func (h *handler) made(r *http.Request) (inventory.Result, error) {
	var yield *float64
	if strings.TrimSpace(r.FormValue("yield")) != "" {
		n, err := amount(r, "yield")
		if err != nil {
			return inventory.Result{}, err
		}
		yield = &n
	}
	return h.svc.Made(r.Context(), r.FormValue("product"), yield)
}

func (h *handler) cooked(r *http.Request) (inventory.Result, error) {
	return h.svc.Cooked(r.Context(), r.FormValue("recipe"))
}

func (h *handler) set(r *http.Request) (inventory.Result, error) {
	n, err := amount(r, "amount")
	if err != nil {
		return inventory.Result{}, err
	}
	return h.svc.Set(r.Context(), r.FormValue("item"), n)
}

func (h *handler) herb(r *http.Request) (inventory.Result, error) {
	if r.FormValue("have") == "1" {
		return h.svc.Have(r.Context(), r.FormValue("herb"))
	}
	return h.svc.Out(r.Context(), r.FormValue("herb"))
}

// undo reports the undone entry with its deltas reversed: what undoing it did.
func (h *handler) undo(r *http.Request) (inventory.Result, error) {
	e, err := h.svc.Undo(r.Context())
	if err != nil {
		return inventory.Result{}, err
	}
	e.Description = "undid: " + e.Description
	for i := range e.Deltas {
		e.Deltas[i].Amount = 0 - e.Deltas[i].Amount // not -x, which turns 0 into -0
	}
	return inventory.Result{Entry: e}, nil
}
