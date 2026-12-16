package inventory

import "context"

// Store persists items, settings and the change log. Implementations must make
// Apply and UndoLast atomic.
type Store interface {
	Items(ctx context.Context) ([]Item, error)                   // seed order
	SetMin(ctx context.Context, item string, min *float64) error // ErrNotFound
	BatchDefs(ctx context.Context) (map[string]BatchDef, error)
	SetBatchDef(ctx context.Context, d BatchDef) error   // replaces whole def incl. inputs
	Recipes(ctx context.Context) ([]Recipe, error)       // sorted by name
	PutRecipe(ctx context.Context, r Recipe) error       // insert or replace
	DeleteRecipe(ctx context.Context, name string) error // ErrNotFound
	Apply(ctx context.Context, kind EntryKind, desc string, deltas []Qty) (LogEntry, error)
	SetTo(ctx context.Context, item string, amount float64, desc string) (LogEntry, error) // logs the difference atomically
	Log(ctx context.Context, n int) ([]LogEntry, error)                                    // newest first
	UndoLast(ctx context.Context) (LogEntry, error)                                        // ErrNothingToUndo
	Close() error
}
