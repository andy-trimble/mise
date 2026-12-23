package logging

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/andy-trimble/mise/inventory"
)

// store logs each call to the Store it wraps. The methods are written out
// rather than promoted from an embedded Store, so one added to the interface
// can't go unlogged.
type store struct {
	next inventory.Store
	log  *slog.Logger
}

// WrapStore returns s with every call logged as "db call" and timed.
func WrapStore(s inventory.Store, l *slog.Logger) inventory.Store { return &store{s, l} }

// done logs a finished call. Outcomes that aren't database faults (nothing
// matched, or the caller went away) stay at debug.
func (s *store) done(ctx context.Context, op string, start time.Time, err error) {
	attrs := []slog.Attr{slog.String("op", op), slog.Float64("duration_ms", Millis(time.Since(start)))}
	level := slog.LevelDebug
	if err != nil {
		attrs = append(attrs, slog.Any("error", err))
		// The driver may report a cancelled call with its own interrupt error,
		// so look at the context, not err.
		expected := errors.Is(err, inventory.ErrNotFound) || errors.Is(err, inventory.ErrNothingToUndo) ||
			errors.Is(ctx.Err(), context.Canceled)
		if !expected {
			level = slog.LevelError
		}
	} else if isQuiet(ctx) {
		return
	}
	s.log.LogAttrs(ctx, level, "db call", attrs...)
}

func (s *store) Items(ctx context.Context) (items []inventory.Item, err error) {
	defer func(t time.Time) { s.done(ctx, "Items", t, err) }(time.Now())
	return s.next.Items(ctx)
}

func (s *store) SetMin(ctx context.Context, item string, min *float64) (err error) {
	defer func(t time.Time) { s.done(ctx, "SetMin", t, err) }(time.Now())
	return s.next.SetMin(ctx, item, min)
}

func (s *store) BatchDefs(ctx context.Context) (defs map[string]inventory.BatchDef, err error) {
	defer func(t time.Time) { s.done(ctx, "BatchDefs", t, err) }(time.Now())
	return s.next.BatchDefs(ctx)
}

func (s *store) SetBatchDef(ctx context.Context, d inventory.BatchDef) (err error) {
	defer func(t time.Time) { s.done(ctx, "SetBatchDef", t, err) }(time.Now())
	return s.next.SetBatchDef(ctx, d)
}

func (s *store) Recipes(ctx context.Context) (rs []inventory.Recipe, err error) {
	defer func(t time.Time) { s.done(ctx, "Recipes", t, err) }(time.Now())
	return s.next.Recipes(ctx)
}

func (s *store) PutRecipe(ctx context.Context, r inventory.Recipe) (err error) {
	defer func(t time.Time) { s.done(ctx, "PutRecipe", t, err) }(time.Now())
	return s.next.PutRecipe(ctx, r)
}

func (s *store) DeleteRecipe(ctx context.Context, name string) (err error) {
	defer func(t time.Time) { s.done(ctx, "DeleteRecipe", t, err) }(time.Now())
	return s.next.DeleteRecipe(ctx, name)
}

func (s *store) Apply(ctx context.Context, kind inventory.EntryKind, desc string, deltas []inventory.Qty) (e inventory.LogEntry, err error) {
	defer func(t time.Time) { s.done(ctx, "Apply", t, err) }(time.Now())
	return s.next.Apply(ctx, kind, desc, deltas)
}

func (s *store) SetTo(ctx context.Context, item string, amount float64, desc string) (e inventory.LogEntry, err error) {
	defer func(t time.Time) { s.done(ctx, "SetTo", t, err) }(time.Now())
	return s.next.SetTo(ctx, item, amount, desc)
}

func (s *store) Log(ctx context.Context, n int) (es []inventory.LogEntry, err error) {
	defer func(t time.Time) { s.done(ctx, "Log", t, err) }(time.Now())
	return s.next.Log(ctx, n)
}

func (s *store) UndoLast(ctx context.Context) (e inventory.LogEntry, err error) {
	defer func(t time.Time) { s.done(ctx, "UndoLast", t, err) }(time.Now())
	return s.next.UndoLast(ctx)
}

func (s *store) Close() (err error) {
	defer func(t time.Time) { s.done(context.Background(), "Close", t, err) }(time.Now())
	return s.next.Close()
}
