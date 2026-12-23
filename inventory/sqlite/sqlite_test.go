package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

var ctx = context.Background()

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func onHand(t *testing.T, s *Store) map[string]float64 {
	t.Helper()
	items, err := s.Items(ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]float64{}
	for _, it := range items {
		m[it.Name] = it.OnHand
	}
	return m
}

func TestStore_SeedsItems(t *testing.T) {
	items, err := open(t).Items(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "espagnole", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "demi", Kind: inventory.KindProduct, Unit: "tbsp"},
		{Name: "chicken-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "onion", Kind: inventory.KindIngredient},
		{Name: "carrot", Kind: inventory.KindIngredient},
		{Name: "celery", Kind: inventory.KindIngredient},
		{Name: "parsley", Kind: inventory.KindHerb, Unit: "bunch"},
		{Name: "thyme", Kind: inventory.KindHerb, Unit: "bunch"},
	}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("got %+v", items)
	}
}

func TestStore_ReopenDoesNotReseed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "m.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, inventory.EntryAdjust, "add", []inventory.Qty{{Item: "onion", Amount: 5}}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := onHand(t, s)
	if len(m) != 9 || m["onion"] != 5 {
		t.Fatalf("got %v", m)
	}
}

func TestStore_ApplyUpdatesAndLogs(t *testing.T) {
	s := open(t)
	deltas := []inventory.Qty{{Item: "beef-stock", Amount: 16}, {Item: "onion", Amount: -2}}
	if _, err := s.Apply(ctx, inventory.EntryBatch, "made beef stock (16 cups)", deltas); err != nil {
		t.Fatal(err)
	}
	m := onHand(t, s)
	if m["beef-stock"] != 16 || m["onion"] != -2 {
		t.Fatalf("got %v", m)
	}
	log, err := s.Log(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Kind != inventory.EntryBatch || log[0].Description != "made beef stock (16 cups)" ||
		!reflect.DeepEqual(log[0].Deltas, deltas) || log[0].Undone || log[0].At.IsZero() {
		t.Fatalf("got %+v", log)
	}
}

func TestStore_ApplyUnknownItemIsAtomic(t *testing.T) {
	s := open(t)
	_, err := s.Apply(ctx, inventory.EntryAdjust, "x", []inventory.Qty{{Item: "onion", Amount: 1}, {Item: "leek", Amount: 1}})
	if !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if onHand(t, s)["onion"] != 0 {
		t.Fatal("onion changed")
	}
	if log, _ := s.Log(ctx, 10); len(log) != 0 {
		t.Fatalf("log not empty: %+v", log)
	}
}

func TestStore_UndoLast(t *testing.T) {
	s := open(t)
	s.Apply(ctx, inventory.EntryAdjust, "A", []inventory.Qty{{Item: "onion", Amount: 3}})
	s.Apply(ctx, inventory.EntryAdjust, "B", []inventory.Qty{{Item: "onion", Amount: 2}, {Item: "carrot", Amount: 1}})
	e, err := s.UndoLast(ctx)
	if err != nil || e.Description != "B" {
		t.Fatalf("undo 1: %+v %v", e, err)
	}
	if m := onHand(t, s); m["onion"] != 3 || m["carrot"] != 0 {
		t.Fatalf("after undo 1: %v", m)
	}
	e, err = s.UndoLast(ctx)
	if err != nil || e.Description != "A" {
		t.Fatalf("undo 2: %+v %v", e, err)
	}
	if onHand(t, s)["onion"] != 0 {
		t.Fatal("onion not restored")
	}
	log, _ := s.Log(ctx, 10)
	if len(log) != 2 || !log[0].Undone || !log[1].Undone || log[0].Description != "B" {
		t.Fatalf("log: %+v", log)
	}
}

func TestStore_UndoEmpty(t *testing.T) {
	s := open(t)
	if _, err := s.UndoLast(ctx); !errors.Is(err, inventory.ErrNothingToUndo) {
		t.Fatalf("fresh: %v", err)
	}
	s.Apply(ctx, inventory.EntryAdjust, "A", []inventory.Qty{{Item: "onion", Amount: 1}})
	s.UndoLast(ctx)
	if _, err := s.UndoLast(ctx); !errors.Is(err, inventory.ErrNothingToUndo) {
		t.Fatalf("after all undone: %v", err)
	}
}

func TestStore_BatchDefRoundTrip(t *testing.T) {
	s := open(t)
	s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: []inventory.Qty{{Item: "onion", Amount: 2}, {Item: "carrot", Amount: 2}}})
	want := inventory.BatchDef{Product: "beef-stock", Yield: 12, Inputs: []inventory.Qty{{Item: "celery", Amount: 3}}}
	if err := s.SetBatchDef(ctx, want); err != nil {
		t.Fatal(err)
	}
	defs, err := s.BatchDefs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 1 || !reflect.DeepEqual(defs["beef-stock"], want) {
		t.Fatalf("got %+v", defs)
	}
}

func TestStore_Recipes(t *testing.T) {
	s := open(t)
	s.PutRecipe(ctx, inventory.Recipe{Name: "risotto", Uses: []inventory.Qty{{Item: "chicken-stock", Amount: 2}}})
	s.PutRecipe(ctx, inventory.Recipe{Name: "french onion", Uses: []inventory.Qty{{Item: "beef-stock", Amount: 2}}})
	r2 := inventory.Recipe{Name: "risotto", Uses: []inventory.Qty{{Item: "chicken-stock", Amount: 3}, {Item: "demi", Amount: 1}}}
	s.PutRecipe(ctx, r2)
	rs, err := s.Recipes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Name != "french onion" || !reflect.DeepEqual(rs[1], r2) {
		t.Fatalf("got %+v", rs)
	}
	if err := s.DeleteRecipe(ctx, "risotto"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRecipe(ctx, "risotto"); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestStore_SetMin(t *testing.T) {
	s := open(t)
	v := 8.0
	if err := s.SetMin(ctx, "beef-stock", &v); err != nil {
		t.Fatal(err)
	}
	items, _ := s.Items(ctx)
	if items[0].Min == nil || *items[0].Min != 8 {
		t.Fatalf("got %+v", items[0])
	}
	s.SetMin(ctx, "beef-stock", nil)
	items, _ = s.Items(ctx)
	if items[0].Min != nil {
		t.Fatal("min not cleared")
	}
	if err := s.SetMin(ctx, "leek", &v); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("leek: %v", err)
	}
}

func TestStore_SchemaVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	latest := len(migrations)
	for _, wantFrom := range []int{0, latest} {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if from, to := s.SchemaVersions(); from != wantFrom || to != latest {
			t.Errorf("SchemaVersions = %d, %d; want %d, %d", from, to, wantFrom, latest)
		}
		s.Close()
	}
}
