package inventory_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/inventory/sqlite"
)

var ctx = context.Background()

func ptr(v float64) *float64 { return &v }

func newSvc(t *testing.T) *inventory.Service {
	t.Helper()
	st, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &inventory.Service{Store: st}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func amounts(t *testing.T, s *inventory.Service) map[string]float64 {
	t.Helper()
	st, err := s.Status(ctx)
	must(t, err)
	m := map[string]float64{}
	for _, it := range st.Items {
		m[it.Name] = it.OnHand
	}
	return m
}

func mirepoix(n float64) []inventory.Qty {
	return []inventory.Qty{{Item: "onion", Amount: n}, {Item: "carrot", Amount: n}, {Item: "celery", Amount: n}}
}

// setup gives beef and demi batch defs and veg 3/3/3.
func setup(t *testing.T) *inventory.Service {
	s := newSvc(t)
	must(t, s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: mirepoix(2)}))
	must(t, s.SetBatchDef(ctx, inventory.BatchDef{Product: "demi", Yield: 32,
		Inputs: append([]inventory.Qty{{Item: "beef-stock", Amount: 8}}, mirepoix(1)...)}))
	for _, v := range []string{"onion", "carrot", "celery"} {
		_, err := s.Set(ctx, v, 3)
		must(t, err)
	}
	return s
}

func TestService_MadeDeductsInputs(t *testing.T) {
	s := setup(t)
	r, err := s.Made(ctx, "beef", nil)
	must(t, err)
	m := amounts(t, s)
	if m["beef-stock"] != 16 || m["onion"] != 1 || m["carrot"] != 1 || m["celery"] != 1 {
		t.Fatalf("got %v", m)
	}
	if r.Entry.Kind != inventory.EntryBatch || r.Entry.Description != "made beef stock (16 cups)" {
		t.Fatalf("entry %+v", r.Entry)
	}
}

func TestService_MadeYieldOverrideKeepsInputs(t *testing.T) {
	s := setup(t)
	_, err := s.Made(ctx, "beef", ptr(12))
	must(t, err)
	m := amounts(t, s)
	if m["beef-stock"] != 12 || m["onion"] != 1 || m["carrot"] != 1 || m["celery"] != 1 {
		t.Fatalf("got %v", m)
	}
}

func TestService_MadeDemiDeductsBeef(t *testing.T) {
	s := setup(t)
	_, err := s.Set(ctx, "beef-stock", 10)
	must(t, err)
	_, err = s.Made(ctx, "demi", nil)
	must(t, err)
	m := amounts(t, s)
	if m["beef-stock"] != 2 || m["demi"] != 32 {
		t.Fatalf("got %v", m)
	}
}

func TestService_MadeWithoutDefIsInvalid(t *testing.T) {
	_, err := newSvc(t).Made(ctx, "chicken", nil)
	if !errors.Is(err, inventory.ErrInvalid) || !strings.Contains(err.Error(), "mise batch set") {
		t.Fatalf("err = %v", err)
	}
}

func TestService_CookedDeducts(t *testing.T) {
	s := newSvc(t)
	r, err := s.AddRecipe(ctx, "Risotto", "chicken", 2, 1)
	must(t, err)
	if r.Name != "risotto" || !reflect.DeepEqual(r.Uses, []inventory.Qty{{Item: "chicken-stock", Amount: 2}, {Item: "demi", Amount: 1}}) {
		t.Fatalf("recipe %+v", r)
	}
	s.Set(ctx, "chicken", 4)
	s.Set(ctx, "demi", 2)
	res, err := s.Cooked(ctx, "risotto")
	must(t, err)
	m := amounts(t, s)
	if m["chicken-stock"] != 2 || m["demi"] != 1 || res.Entry.Description != "cooked risotto" || res.Entry.Kind != inventory.EntryCook {
		t.Fatalf("got %v %+v", m, res.Entry)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings %v", res.Warnings)
	}
}

func TestService_NegativeWarns(t *testing.T) {
	s := newSvc(t)
	_, err := s.AddRecipe(ctx, "risotto", "chicken", 2, 1)
	must(t, err)
	s.Set(ctx, "chicken", 1)
	s.Set(ctx, "demi", 5)
	res, err := s.Cooked(ctx, "risotto")
	must(t, err)
	want := []string{"chicken stock is now -1 cup — fix with: mise set chicken-stock <amount>"}
	if !reflect.DeepEqual(res.Warnings, want) {
		t.Fatalf("warnings %q", res.Warnings)
	}
}

func TestService_SetLogsDelta(t *testing.T) {
	s := newSvc(t)
	s.Set(ctx, "onion", 5)
	r, err := s.Set(ctx, "onions", 2)
	must(t, err)
	if r.Entry.Kind != inventory.EntryAdjust || !reflect.DeepEqual(r.Entry.Deltas, []inventory.Qty{{Item: "onion", Amount: -3}}) {
		t.Fatalf("entry %+v", r.Entry)
	}
	_, err = s.Undo(ctx)
	must(t, err)
	if amounts(t, s)["onion"] != 5 {
		t.Fatal("undo did not restore onion")
	}
}

func TestService_UnknownItemNoLog(t *testing.T) {
	s := newSvc(t)
	if _, err := s.Add(ctx, "leek", 1); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("add leek: %v", err)
	}
	if _, err := s.Cooked(ctx, "nope"); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("cooked nope: %v", err)
	}
	if _, err := s.Set(ctx, "leek", 1); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("set leek: %v", err)
	}
	log, err := s.Log(ctx, 10)
	must(t, err)
	if len(log) != 0 {
		t.Fatalf("log %+v", log)
	}
}

func TestService_RejectsInvalidAmounts(t *testing.T) {
	s := setup(t)
	bad := map[string]error{}
	_, bad["set -1"] = s.Set(ctx, "onion", -1)
	bad["min -1"] = s.SetMin(ctx, "demi", -1)
	bad["yield 0"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 0, Inputs: mirepoix(2)})
	bad["input 0"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: mirepoix(0)})
	bad["unknown input"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: []inventory.Qty{{Item: "leek", Amount: 1}}})
	bad["def for ingredient"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "onion", Yield: 1})
	_, bad["made yield 0"] = s.Made(ctx, "beef", ptr(0))
	_, bad["fish stock"] = s.AddRecipe(ctx, "bouillabaisse", "fish", 2, 1)
	_, bad["recipe cups -1"] = s.AddRecipe(ctx, "x", "beef", -1, 1)
	for name, err := range bad {
		if !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := s.Add(ctx, "onion", -1); err != nil {
		t.Errorf("negative add: %v", err)
	}
	if err := s.SetMin(ctx, "onion", 4); err != nil {
		t.Errorf("min on ingredient: %v", err)
	}
	if err := s.SetMin(ctx, "leek", 4); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("min leek: %v", err)
	}
}

func TestService_StatusUsesPlan(t *testing.T) {
	s := setup(t)
	s.Set(ctx, "beef", 6)
	s.Set(ctx, "demi", 3)
	s.Set(ctx, "chicken", 14)
	s.Set(ctx, "celery", 4)
	must(t, s.SetMin(ctx, "beef", 8))
	must(t, s.SetMin(ctx, "demi", 4))
	must(t, s.SetMin(ctx, "chicken", 8))
	st, err := s.Status(ctx)
	must(t, err)
	if len(st.Items) != 9 || len(st.Steps) != 2 || st.Steps[0].Product != "beef-stock" || st.Steps[1].Product != "demi" {
		t.Fatalf("status %+v", st)
	}
}

func TestService_SettingsReadBack(t *testing.T) {
	s := setup(t)
	d, ok, err := s.BatchDef(ctx, "beef")
	must(t, err)
	if !ok || d.Yield != 16 {
		t.Fatalf("beef def %+v %v", d, ok)
	}
	if _, ok, _ := s.BatchDef(ctx, "chicken"); ok {
		t.Fatal("chicken def should be unset")
	}
	s.AddRecipe(ctx, "risotto", "chicken", 2, 1)
	rs, err := s.Recipes(ctx)
	must(t, err)
	if len(rs) != 1 {
		t.Fatalf("recipes %+v", rs)
	}
	must(t, s.RemoveRecipe(ctx, "Risotto"))
	if err := s.RemoveRecipe(ctx, "risotto"); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("remove again: %v", err)
	}
}

func TestFormatAmount(t *testing.T) {
	cases := []struct {
		v    float64
		unit string
		want string
	}{{16, "cups", "16 cups"}, {1.5, "tbsp", "1.5 tbsp"}, {3, "", "3"}, {-1, "cups", "-1 cup"}, {1, "cups", "1 cup"}, {0.5, "cups", "0.5 cups"}, {1, "tbsp", "1 tbsp"}, {-2, "cups", "-2 cups"}}
	for _, c := range cases {
		if got := inventory.FormatAmount(c.v, c.unit); got != c.want {
			t.Errorf("FormatAmount(%v,%q) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
}

func TestFormatQty(t *testing.T) {
	cases := []struct {
		q    inventory.Qty
		unit string
		want string
	}{
		{inventory.Qty{Item: "onion", Amount: 2}, "", "2 onions"},
		{inventory.Qty{Item: "onion", Amount: 1}, "", "1 onion"},
		{inventory.Qty{Item: "carrot", Amount: 0.5}, "", "0.5 carrots"},
		{inventory.Qty{Item: "carrot", Amount: -1}, "", "-1 carrot"},
		{inventory.Qty{Item: "celery", Amount: 3}, "", "3 celery"},
		{inventory.Qty{Item: "beef-stock", Amount: 8}, "cups", "8 cups beef stock"},
		{inventory.Qty{Item: "beef-stock", Amount: 1}, "cups", "1 cup beef stock"},
	}
	for _, c := range cases {
		if got := inventory.FormatQty(c.q, c.unit); got != c.want {
			t.Errorf("FormatQty(%+v,%q) = %q, want %q", c.q, c.unit, got, c.want)
		}
	}
}

func TestService_AddDescriptionPlural(t *testing.T) {
	s := newSvc(t)
	r, err := s.Add(ctx, "carrot", 3)
	must(t, err)
	if r.Entry.Description != "added 3 carrots" {
		t.Fatalf("description %q", r.Entry.Description)
	}
}

// Result reports items below zero as data as well as in the warning text.
func TestService_BelowZero(t *testing.T) {
	s := setup(t)
	_, err := s.Set(ctx, "onion", 1)
	must(t, err)
	r, err := s.Made(ctx, "beef", nil)
	must(t, err)
	if want := []inventory.Qty{{Item: "onion", Amount: -1}}; !reflect.DeepEqual(r.BelowZero, want) {
		t.Errorf("BelowZero = %v, want %v", r.BelowZero, want)
	}
	if want := "onion is now -1 — fix with: mise set onion <amount>"; len(r.Warnings) == 0 || r.Warnings[0] != want {
		t.Errorf("warnings %q", r.Warnings)
	}

	r, err = setup(t).Made(ctx, "beef", nil)
	must(t, err)
	if len(r.BelowZero) != 0 {
		t.Errorf("BelowZero = %v with enough of everything", r.BelowZero)
	}
}

// afterApply runs a hook as soon as a change is saved; if it returns an error,
// later reads fail with it.
type afterApply struct {
	inventory.Store
	hook func() error
	err  error
}

func (s *afterApply) Apply(ctx context.Context, k inventory.EntryKind, desc string, d []inventory.Qty) (inventory.LogEntry, error) {
	e, err := s.Store.Apply(ctx, k, desc, d)
	s.err = s.hook()
	return e, err
}

func (s *afterApply) Items(ctx context.Context) ([]inventory.Item, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.Store.Items(ctx)
}

// Once a change is saved it's a success, whatever happens next: reporting a
// failure would invite repeating it.
func TestService_SavedChangeIsNotAFailure(t *testing.T) {
	t.Run("caller leaves", func(t *testing.T) {
		s := setup(t)
		_, err := s.Set(ctx, "onion", 1)
		must(t, err)
		ctx, cancel := context.WithCancel(ctx)
		s.Store = &afterApply{Store: s.Store, hook: func() error { cancel(); return nil }}
		r, err := s.Made(ctx, "beef", nil)
		if err != nil || r.Entry.ID == 0 || len(r.BelowZero) != 1 {
			t.Errorf("Made = %+v, %v", r, err)
		}
	})
	t.Run("read fails", func(t *testing.T) {
		s := setup(t)
		s.Store = &afterApply{Store: s.Store, hook: func() error { return errors.New("disk I/O error") }}
		r, err := s.Made(ctx, "beef", nil)
		want := "saved, but couldn't check what's left: disk I/O error"
		if err != nil || r.Entry.ID == 0 || len(r.Warnings) == 0 || r.Warnings[0] != want {
			t.Errorf("Made = %+v, %v", r, err)
		}
	})
}
