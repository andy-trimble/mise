// Package sqlite implements inventory.Store on a single SQLite file.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/andy-trimble/mise/inventory"
)

// Store is an inventory.Store backed by SQLite.
type Store struct {
	db                   *sql.DB
	schemaFrom, schemaTo int
}

var _ inventory.Store = (*Store)(nil)

// Open opens (creating and migrating if needed) the database at path.
// ":memory:" opens a private in-memory database.
func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	// busy_timeout first so the journal_mode switch also waits; immediate
	// transactions take the write lock up front so concurrent writers queue
	// instead of failing with SQLITE_BUSY.
	q := "?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_txlock=immediate"
	if path != ":memory:" {
		dsn = "file:" + (&url.URL{Path: path}).EscapedPath()
	}
	dsn += q
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1)
	}
	from, to, err := migrate(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if err := useWAL(db); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db, schemaFrom: from, schemaTo: to}, nil
}

// SchemaVersions returns the schema version Open found and the version after
// any upgrade. A new database starts at 0.
func (s *Store) SchemaVersions() (from, to int) { return s.schemaFrom, s.schemaTo }

// useWAL switches the file to WAL so readers don't block writers. The switch
// needs exclusive access and SQLite doesn't wait for it, so retry while busy.
// WAL is persistent: once set, later opens find it already on.
func useWAL(db *sql.DB) error {
	var err error
	for i := 0; i < 100; i++ {
		var mode string
		if err = db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err == nil && strings.EqualFold(mode, "wal") {
			return nil
		}
		if err = db.QueryRow(`PRAGMA journal_mode=WAL`).Scan(&mode); err == nil && strings.EqualFold(mode, "wal") {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("switching to WAL: %v", err)
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Items(ctx context.Context) ([]inventory.Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, kind, unit, on_hand, minimum FROM items ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []inventory.Item
	for rows.Next() {
		var it inventory.Item
		var min sql.NullFloat64
		if err := rows.Scan(&it.Name, &it.Kind, &it.Unit, &it.OnHand, &min); err != nil {
			return nil, err
		}
		if min.Valid {
			v := min.Float64
			it.Min = &v
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SetMin(ctx context.Context, item string, min *float64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE items SET minimum = ? WHERE name = ?`, min, item)
	if err != nil {
		return err
	}
	return requireRow(res, "item", item)
}

func (s *Store) BatchDefs(ctx context.Context) (map[string]inventory.BatchDef, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.product, d.yield, i.item, i.amount
		FROM batch_defs d LEFT JOIN batch_inputs i ON i.product = d.product
		ORDER BY d.product, i.seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]inventory.BatchDef{}
	for rows.Next() {
		var p string
		var y float64
		var item sql.NullString
		var amt sql.NullFloat64
		if err := rows.Scan(&p, &y, &item, &amt); err != nil {
			return nil, err
		}
		d := out[p]
		d.Product, d.Yield = p, y
		if item.Valid {
			d.Inputs = append(d.Inputs, inventory.Qty{Item: item.String, Amount: amt.Float64})
		}
		out[p] = d
	}
	return out, rows.Err()
}

func (s *Store) SetBatchDef(ctx context.Context, d inventory.BatchDef) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM batch_defs WHERE product = ?`, d.Product); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO batch_defs (product, yield) VALUES (?, ?)`, d.Product, d.Yield); err != nil {
			return fkErr(err, "item", d.Product)
		}
		for i, in := range d.Inputs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO batch_inputs (product, seq, item, amount) VALUES (?, ?, ?, ?)`,
				d.Product, i, in.Item, in.Amount); err != nil {
				return fkErr(err, "item", in.Item)
			}
		}
		return nil
	})
}

func (s *Store) Recipes(ctx context.Context) ([]inventory.Recipe, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.name, u.item, u.amount
		FROM recipes r LEFT JOIN recipe_uses u ON u.recipe = r.name
		ORDER BY r.name, u.seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []inventory.Recipe
	for rows.Next() {
		var name string
		var item sql.NullString
		var amt sql.NullFloat64
		if err := rows.Scan(&name, &item, &amt); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, inventory.Recipe{Name: name})
		}
		if item.Valid {
			r := &out[len(out)-1]
			r.Uses = append(r.Uses, inventory.Qty{Item: item.String, Amount: amt.Float64})
		}
	}
	return out, rows.Err()
}

func (s *Store) PutRecipe(ctx context.Context, r inventory.Recipe) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM recipes WHERE name = ?`, r.Name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recipes (name) VALUES (?)`, r.Name); err != nil {
			return err
		}
		for i, u := range r.Uses {
			if _, err := tx.ExecContext(ctx, `INSERT INTO recipe_uses (recipe, seq, item, amount) VALUES (?, ?, ?, ?)`,
				r.Name, i, u.Item, u.Amount); err != nil {
				return fkErr(err, "item", u.Item)
			}
		}
		return nil
	})
}

func (s *Store) DeleteRecipe(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM recipes WHERE name = ?`, name)
	if err != nil {
		return err
	}
	return requireRow(res, "recipe", name)
}

func (s *Store) Apply(ctx context.Context, kind inventory.EntryKind, desc string, deltas []inventory.Qty) (inventory.LogEntry, error) {
	var e inventory.LogEntry
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		e, err = applyTx(ctx, tx, kind, desc, deltas)
		return err
	})
	return e, err
}

// SetTo sets item to amount, logging the difference, all in one transaction.
func (s *Store) SetTo(ctx context.Context, item string, amount float64, desc string) (inventory.LogEntry, error) {
	var e inventory.LogEntry
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var cur float64
		err := tx.QueryRowContext(ctx, `SELECT on_hand FROM items WHERE name = ?`, item).Scan(&cur)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown item %q", inventory.ErrNotFound, item)
		}
		if err != nil {
			return err
		}
		e, err = applyTx(ctx, tx, inventory.EntryAdjust, desc, []inventory.Qty{{Item: item, Amount: amount - cur}})
		return err
	})
	return e, err
}

func applyTx(ctx context.Context, tx *sql.Tx, kind inventory.EntryKind, desc string, deltas []inventory.Qty) (inventory.LogEntry, error) {
	e := inventory.LogEntry{At: time.Now().UTC().Truncate(time.Second), Kind: kind, Description: desc, Deltas: deltas}
	err := func() error {
		if err := applyDeltas(ctx, tx, deltas, 1); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO log (at, kind, description) VALUES (?, ?, ?)`,
			e.At.Format(time.RFC3339), string(kind), desc)
		if err != nil {
			return err
		}
		if e.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		for i, d := range deltas {
			if _, err := tx.ExecContext(ctx, `INSERT INTO log_deltas (log_id, seq, item, delta) VALUES (?, ?, ?, ?)`,
				e.ID, i, d.Item, d.Amount); err != nil {
				return err
			}
		}
		return nil
	}()
	return e, err
}

func applyDeltas(ctx context.Context, tx *sql.Tx, deltas []inventory.Qty, sign float64) error {
	for _, d := range deltas {
		res, err := tx.ExecContext(ctx, `UPDATE items SET on_hand = on_hand + ? WHERE name = ?`, sign*d.Amount, d.Item)
		if err != nil {
			return err
		}
		if err := requireRow(res, "item", d.Item); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Log(ctx context.Context, n int) ([]inventory.LogEntry, error) {
	return s.entries(ctx, s.db, `SELECT id, at, kind, description, undone FROM log ORDER BY id DESC LIMIT ?`, n)
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

func (s *Store) entries(ctx context.Context, q querier, query string, args ...any) ([]inventory.LogEntry, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var out []inventory.LogEntry
	for rows.Next() {
		var e inventory.LogEntry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Kind, &e.Description, &e.Undone); err != nil {
			rows.Close()
			return nil, err
		}
		if e.At, err = time.Parse(time.RFC3339, at); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		drows, err := q.QueryContext(ctx, `SELECT item, delta FROM log_deltas WHERE log_id = ? ORDER BY seq`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for drows.Next() {
			var d inventory.Qty
			if err := drows.Scan(&d.Item, &d.Amount); err != nil {
				drows.Close()
				return nil, err
			}
			out[i].Deltas = append(out[i].Deltas, d)
		}
		drows.Close()
	}
	return out, nil
}

func (s *Store) UndoLast(ctx context.Context) (inventory.LogEntry, error) {
	var e inventory.LogEntry
	err := s.tx(ctx, func(tx *sql.Tx) error {
		es, err := s.entries(ctx, tx, `SELECT id, at, kind, description, undone FROM log WHERE undone = 0 ORDER BY id DESC LIMIT 1`)
		if err != nil {
			return err
		}
		if len(es) == 0 {
			return inventory.ErrNothingToUndo
		}
		e = es[0]
		if err := applyDeltas(ctx, tx, e.Deltas, -1); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE log SET undone = 1 WHERE id = ?`, e.ID)
		e.Undone = true
		return err
	})
	return e, err
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func requireRow(res sql.Result, what, name string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: unknown %s %q", inventory.ErrNotFound, what, name)
	}
	return nil
}

// fkErr turns a foreign-key failure into ErrNotFound naming the item.
func fkErr(err error, what, name string) error {
	if err != nil && containsFK(err) {
		return fmt.Errorf("%w: unknown %s %q", inventory.ErrNotFound, what, name)
	}
	return err
}

func containsFK(err error) bool {
	return strings.Contains(strings.ToUpper(err.Error()), "FOREIGN KEY")
}
