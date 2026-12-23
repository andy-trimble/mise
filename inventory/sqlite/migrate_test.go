package sqlite

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

// A database created by schema version 1, with data in it, keeps everything
// and gains espagnole when opened.
func TestStore_MigratesV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		migrations[0],
		`PRAGMA user_version = 1`,
		`UPDATE items SET on_hand = 6, minimum = 8 WHERE name = 'beef-stock'`,
		`INSERT INTO batch_defs (product, yield) VALUES ('demi', 32)`,
		`INSERT INTO batch_inputs (product, seq, item, amount) VALUES ('demi', 0, 'beef-stock', 8)`,
		`INSERT INTO recipes (name) VALUES ('risotto')`,
		`INSERT INTO recipe_uses (recipe, seq, item, amount) VALUES ('risotto', 0, 'chicken-stock', 2)`,
		`INSERT INTO log (at, kind, description) VALUES ('2026-12-01T10:00:00Z', 'adjust', 'set beef stock to 6')`,
		`INSERT INTO log_deltas (log_id, seq, item, delta) VALUES (1, 0, 'beef-stock', 6)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if from, to := s.SchemaVersions(); from != 1 || to != len(migrations) {
		t.Errorf("SchemaVersions = %d, %d", from, to)
	}
	items, err := s.Items(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, it := range items {
		names = append(names, it.Name)
	}
	want := []string{"beef-stock", "espagnole", "demi", "chicken-stock", "onion", "carrot", "celery", "parsley", "thyme"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("order %v", names)
	}
	if items[0].OnHand != 6 || items[0].Min == nil || *items[0].Min != 8 {
		t.Errorf("beef changed: %+v", items[0])
	}
	if e := items[1]; e.Kind != inventory.KindProduct || e.Unit != "cups" || e.OnHand != 0 || e.Min != nil {
		t.Errorf("espagnole: %+v", e)
	}
	defs, _ := s.BatchDefs(ctx)
	if d := defs["demi"]; d.Yield != 32 || !reflect.DeepEqual(d.Inputs, []inventory.Qty{{Item: "beef-stock", Amount: 8}}) {
		t.Errorf("demi def: %+v", d)
	}
	rs, _ := s.Recipes(ctx)
	if len(rs) != 1 || rs[0].Name != "risotto" {
		t.Errorf("recipes: %+v", rs)
	}
	log, _ := s.Log(ctx, 10)
	if len(log) != 1 || log[0].Description != "set beef stock to 6" {
		t.Errorf("log: %+v", log)
	}
}

func TestStore_MigratesV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		migrations[0], migrations[1], `PRAGMA user_version = 2`,
		`UPDATE items SET on_hand = 3 WHERE name = 'espagnole'`,
		`UPDATE items SET on_hand = 1 WHERE name = 'onion'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items, _ := s.Items(ctx)
	var names []string
	m := map[string]inventory.Item{}
	for _, it := range items {
		names = append(names, it.Name)
		m[it.Name] = it
	}
	want := []string{"beef-stock", "espagnole", "demi", "chicken-stock", "onion", "carrot", "celery", "parsley", "thyme"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("order %v", names)
	}
	if m["espagnole"].OnHand != 3 || m["onion"].OnHand != 1 {
		t.Errorf("data changed: %+v %+v", m["espagnole"], m["onion"])
	}
	for _, h := range []string{"parsley", "thyme"} {
		if it := m[h]; it.Kind != inventory.KindHerb || it.Unit != "bunch" || it.OnHand != 0 || it.Min != nil {
			t.Errorf("%s: %+v", h, it)
		}
	}
}
