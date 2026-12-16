package inventory_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func TestService_HaveOutUndo(t *testing.T) {
	s := newSvc(t)
	r, err := s.Have(ctx, "Thyme")
	must(t, err)
	if r.Entry.Description != "have thyme" || amounts(t, s)["thyme"] != 1 {
		t.Fatalf("have: %+v %v", r.Entry, amounts(t, s)["thyme"])
	}
	log, _ := s.Log(ctx, 10)
	r, err = s.Have(ctx, "thyme")
	must(t, err)
	if r.Entry.Description != "already have thyme" {
		t.Errorf("repeat have: %q", r.Entry.Description)
	}
	if log2, _ := s.Log(ctx, 10); len(log2) != len(log) {
		t.Errorf("repeat have wrote a log entry")
	}
	_, err = s.Undo(ctx)
	must(t, err)
	if amounts(t, s)["thyme"] != 0 {
		t.Error("undo didn't mark thyme out")
	}
	r, err = s.Out(ctx, "parsley")
	must(t, err)
	if r.Entry.Description != "already out of parsley" {
		t.Errorf("repeat out: %q", r.Entry.Description)
	}
	if _, err := s.Have(ctx, "onion"); !errors.Is(err, inventory.ErrInvalid) {
		t.Errorf("have onion: %v", err)
	}
	if _, err := s.Have(ctx, "basil"); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("have basil: %v", err)
	}
	if r, err := s.Out(ctx, "thyme"); err != nil || r.Entry.Description != "already out of thyme" {
		t.Errorf("out thyme after undo: %+v %v", r.Entry, err)
	}
}

func TestService_HerbRules(t *testing.T) {
	s := newSvc(t)
	errs := map[string]error{}
	_, errs["set"] = s.Set(ctx, "thyme", 1)
	_, errs["add"] = s.Add(ctx, "thyme", 1)
	errs["min"] = s.SetMin(ctx, "thyme", 1)
	for name, err := range errs {
		if !errors.Is(err, inventory.ErrInvalid) || !strings.Contains(err.Error(), "mise have") {
			t.Errorf("%s: %v", name, err)
		}
	}
	err := s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef", Yield: 16, Inputs: []inventory.Qty{{Item: "thyme", Amount: 1}}})
	if !errors.Is(err, inventory.ErrInvalid) || !strings.Contains(err.Error(), "automatically") {
		t.Errorf("batch set with thyme: %v", err)
	}
}

func TestService_MadeWhileHerbOutWarns(t *testing.T) {
	s := setup(t)
	r, err := s.Made(ctx, "beef", nil)
	must(t, err)
	for _, h := range []string{"parsley", "thyme"} {
		want := "you're marked out of " + h + " — if you have some, run: mise have " + h
		found := false
		for _, w := range r.Warnings {
			found = found || w == want
		}
		if !found {
			t.Errorf("missing warning %q in %q", want, r.Warnings)
		}
	}
	s.Have(ctx, "parsley")
	s.Have(ctx, "thyme")
	r, err = s.Made(ctx, "beef", nil)
	must(t, err)
	for _, w := range r.Warnings {
		if strings.Contains(w, "marked out of") {
			t.Errorf("herb warning after have: %q", w)
		}
	}
}

func herbItems(beef, celery, parsley, thyme float64) []inventory.Item {
	min8 := 8.0
	return []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups", OnHand: beef, Min: &min8},
		{Name: "onion", Kind: inventory.KindIngredient, OnHand: 9},
		{Name: "carrot", Kind: inventory.KindIngredient, OnHand: 9},
		{Name: "celery", Kind: inventory.KindIngredient, OnHand: celery},
		{Name: "parsley", Kind: inventory.KindHerb, Unit: "bunch", OnHand: parsley},
		{Name: "thyme", Kind: inventory.KindHerb, Unit: "bunch", OnHand: thyme},
	}
}

var beefDef = map[string]inventory.BatchDef{"beef-stock": {Product: "beef-stock", Yield: 16, Inputs: mirepoix(2)}}

func TestPlan_HerbsOutMakeStepShort(t *testing.T) {
	s := inventory.Plan(herbItems(0, 9, 1, 0), beefDef)
	if len(s) != 1 || s[0].State != inventory.StepShort || !reflect.DeepEqual(s[0].Missing, []inventory.Qty{{Item: "thyme", Amount: 1}}) {
		t.Fatalf("got %+v", s)
	}
	for _, u := range s[0].Uses {
		if u.Item == "thyme" || u.Item == "parsley" {
			t.Errorf("herb in Uses: %+v", s[0].Uses)
		}
	}
	if s := inventory.Plan(herbItems(0, 9, 1, 1), beefDef); len(s) != 1 || s[0].State != inventory.StepReady {
		t.Errorf("with both herbs: %+v", s)
	}
}

func TestPlan_HerbsAfterVegetables(t *testing.T) {
	s := inventory.Plan(herbItems(0, 0, 0, 0), beefDef)
	want := []inventory.Qty{{Item: "celery", Amount: 2}, {Item: "parsley", Amount: 1}, {Item: "thyme", Amount: 1}}
	if len(s) != 1 || !reflect.DeepEqual(s[0].Missing, want) {
		t.Fatalf("got %+v", s)
	}
}

func TestShopping_HerbsOnlyWhenABatchIsCounted(t *testing.T) {
	items := herbItems(0, 9, 1, 0)
	got := inventory.Shopping(items, inventory.Plan(items, beefDef))
	if !reflect.DeepEqual(got, []inventory.Purchase{{Item: "thyme", Need: 1, Buy: 1}}) {
		t.Errorf("thyme out: %+v", got)
	}
	full := herbItems(20, 9, 0, 0)
	if got := inventory.Shopping(full, inventory.Plan(full, beefDef)); len(got) != 0 {
		t.Errorf("no steps: %+v", got)
	}
	if got := inventory.Shopping(items, inventory.Plan(items, nil)); len(got) != 0 {
		t.Errorf("only a NoBatchDef step: %+v", got)
	}
}
