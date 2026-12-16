package main

import (
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func TestCLI_HaveOut(t *testing.T) {
	c := newCLI(t)
	steps := []struct {
		args []string
		want string
	}{
		{[]string{"have", "thyme"}, "have thyme"},
		{[]string{"have", "thyme"}, "already have thyme"},
		{[]string{"out", "thyme"}, "out of thyme"},
		{[]string{"undo"}, "undid: out of thyme"},
	}
	for _, s := range steps {
		if out := c.ok(s.args...); strings.TrimSpace(out) != s.want {
			t.Errorf("%v: got %q, want %q", s.args, out, s.want)
		}
	}
	if _, errs, code := c.run("have", "basil"); code != 1 || !strings.Contains(errs, `unknown item "basil"`) {
		t.Errorf("have basil: %d %q", code, errs)
	}
	if _, _, code := c.run("have"); code != 2 {
		t.Errorf("have with no herb: exit %d", code)
	}
	if _, errs, code := c.run("set", "thyme", "1"); code != 1 || !strings.Contains(errs, "mise have thyme") {
		t.Errorf("set thyme: %d %q", code, errs)
	}
	_, errs, _ := c.run("help")
	for _, want := range []string{"have <herb>", "Herbs: parsley, thyme."} {
		if !strings.Contains(errs, want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestCLI_StatusHerbs(t *testing.T) {
	c := newCLI(t)
	out := c.ok("status")
	if !strings.Contains(out, "HERBS\nparsley         out\nthyme           out\n") {
		t.Errorf("fresh status:\n%s", out)
	}
	vi, hi := strings.Index(out, "VEGETABLES"), strings.Index(out, "HERBS")
	if vi < 0 || hi < vi {
		t.Fatalf("missing VEGETABLES or HERBS section:\n%s", out)
	}
	veg := out[vi:hi]
	if strings.Contains(veg, "parsley") || strings.Contains(veg, "thyme") {
		t.Errorf("herbs listed under VEGETABLES:\n%s", veg)
	}
	c.ok("have", "parsley")
	if out := c.ok("status"); !strings.Contains(out, "parsley         have\n") {
		t.Errorf("after have parsley:\n%s", out)
	}
}

func TestStatusLines_Herbs(t *testing.T) {
	items := []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "demi", Kind: inventory.KindProduct, Unit: "tbsp"},
		{Name: "celery", Kind: inventory.KindIngredient},
		{Name: "parsley", Kind: inventory.KindHerb, Unit: "bunch"},
		{Name: "thyme", Kind: inventory.KindHerb, Unit: "bunch"},
	}
	short := inventory.Step{Product: "beef-stock", Batches: 1, State: inventory.StepShort,
		Missing: []inventory.Qty{{Item: "celery", Amount: 2}, {Item: "parsley", Amount: 1}, {Item: "thyme", Amount: 1}}}
	if got, want := stepLine([]inventory.Step{short}, 0, items), "Beef stock — short: need 2 more celery, parsley, thyme"; got != want {
		t.Errorf("short:\n got %q\nwant %q", got, want)
	}
	blocked := inventory.Step{Product: "demi", Batches: 1, State: inventory.StepBlocked,
		Uses:    []inventory.Qty{{Item: "beef-stock", Amount: 8}},
		Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}, {Item: "thyme", Amount: 1}}}
	if got := stepLine([]inventory.Step{blocked}, 0, items); !strings.HasSuffix(got, "Also short: need thyme") {
		t.Errorf("blocked: %q", got)
	}
}

func TestCLI_ShoppingHerbs(t *testing.T) {
	c := realCLI(t)
	c.ok("out", "thyme")
	if out := c.ok("shopping"); !strings.HasSuffix(out, "  1 bunch thyme\n") {
		t.Errorf("got %q", out)
	}
}

func TestCLI_HerbWordingFixes(t *testing.T) {
	c := newCLI(t)
	// Fresh DB: herbs are out, nothing to make. Shopping must not claim you have herbs.
	if out := c.ok("shopping"); strings.Contains(out, "you have") || strings.TrimSpace(out) != "Nothing to buy for the make-next list." {
		t.Errorf("shopping on fresh DB: %q", out)
	}
	if _, errs, _ := c.run("have", "onion"); !strings.Contains(errs, "isn't an herb") {
		t.Errorf("have onion: %q", errs)
	}
	if _, errs, _ := c.run("have"); !strings.Contains(errs, "an herb (parsley or thyme)") {
		t.Errorf("have with no arg: %q", errs)
	}
}
