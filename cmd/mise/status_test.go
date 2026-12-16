package main

import (
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func TestCLI_StatusFreshDB(t *testing.T) {
	out := newCLI(t).ok("status")
	for _, s := range []string{"PRODUCT", "VEGETABLES", "beef stock", "chicken stock", "demi-glace", "onion", "carrot", "celery"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in:\n%s", s, out)
		}
	}
	if !strings.Contains(out, "beef stock      0 cups    —") {
		t.Errorf("want — for unset minimum:\n%s", out)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if last := lines[len(lines)-1]; last != "Nothing to make — everything is at or above its minimum." {
		t.Errorf("last line %q", last)
	}
}

func sketch(t *testing.T) *cli {
	c := newCLI(t)
	c.ok("batch", "set", "beef", "--yield", "16", "--input", "onion=2", "--input", "carrot=2", "--input", "celery=2")
	c.ok("batch", "set", "demi", "--yield", "32", "--input", "beef=8", "--input", "onion=1", "--input", "carrot=1", "--input", "celery=1")
	for _, kv := range [][2]string{{"beef", "6"}, {"chicken", "14"}, {"demi", "3"}, {"onion", "3"}, {"carrot", "2"}, {"celery", "4"}} {
		c.ok("set", kv[0], kv[1])
	}
	c.ok("min", "beef", "8")
	c.ok("min", "chicken", "8")
	c.ok("min", "demi", "4")
	c.ok("have", "parsley")
	c.ok("have", "thyme")
	return c
}

func TestCLI_StatusSketch(t *testing.T) {
	c := sketch(t)
	c.ok("set", "carrot", "3") // enough for beef then demi
	out := c.ok("status")
	for _, want := range []string{
		"beef stock      6 cups    8      ▼ below minimum",
		"chicken stock   14 cups   8\n",
		"onion           3\n",
		"MAKE NEXT\n1. Beef stock — ready to make (uses 2 onions, 2 carrots, 2 celery)",
		"2. Demi-glace — ready after step 1 (uses 8 cups beef stock, 1 onion, 1 carrot, 1 celery)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestStatusLines(t *testing.T) {
	min8 := 8.0
	items := []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups", OnHand: 10, Min: &min8},
		{Name: "chicken-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "demi", Kind: inventory.KindProduct, Unit: "tbsp"},
		{Name: "onion", Kind: inventory.KindIngredient},
		{Name: "carrot", Kind: inventory.KindIngredient},
		{Name: "celery", Kind: inventory.KindIngredient},
	}
	mp := func(n float64) []inventory.Qty {
		return []inventory.Qty{{Item: "onion", Amount: n}, {Item: "carrot", Amount: n}, {Item: "celery", Amount: n}}
	}
	cases := []struct {
		name string
		step inventory.Step
		want string
	}{
		{"ready x2", inventory.Step{Product: "beef-stock", Batches: 2, State: inventory.StepReady, Uses: mp(4)},
			"Beef stock ×2 — ready to make (uses 4 onions, 4 carrots, 4 celery)"},
		{"short", inventory.Step{Product: "chicken-stock", Batches: 1, State: inventory.StepShort, Uses: mp(2),
			Missing: []inventory.Qty{{Item: "carrot", Amount: 1}}},
			"Chicken stock — short: need 1 more carrot"},
		{"blocked", inventory.Step{Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}}},
			"Demi-glace — make beef stock first: a batch uses 8 cups beef stock, you have 4 cups."},
		{"short plural", inventory.Step{Product: "chicken-stock", Batches: 1, State: inventory.StepShort, Uses: mp(2),
			Missing: []inventory.Qty{{Item: "onion", Amount: 2}, {Item: "carrot", Amount: 1}}},
			"Chicken stock — short: need 2 more onions, 1 more carrot"},
		{"blocked and short", inventory.Step{Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses:    []inventory.Qty{{Item: "beef-stock", Amount: 8}, {Item: "carrot", Amount: 1}},
			Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}, {Item: "carrot", Amount: 1}}},
			"Demi-glace — make beef stock first: a batch uses 8 cups beef stock, you have 4 cups. Also short: need 1 more carrot"},
		{"below min", inventory.Step{Product: "demi", Batches: 1, State: inventory.StepReadyBelowMin,
			Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, Leaves: []inventory.Qty{{Item: "beef-stock", Amount: 2}}},
			"Demi-glace — ready, but leaves beef stock at 2 cups, below the minimum of 8"},
		{"no def", inventory.Step{Product: "chicken-stock", Batches: 1, State: inventory.StepNoBatchDef},
			"Chicken stock — batch recipe not set — run: mise batch set chicken-stock --yield N --input onion=N ..."},
	}
	for _, c := range cases {
		if got := stepLine([]inventory.Step{c.step}, 0, items); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}

	items = append(items, inventory.Item{Name: "espagnole", Kind: inventory.KindProduct, Unit: "cups"})
	steps := []inventory.Step{
		{Product: "beef-stock", Batches: 1, State: inventory.StepReady, Uses: mp(2)},
		{Product: "espagnole", Batches: 1, State: inventory.StepReady, Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, After: []string{"beef-stock"}},
		{Product: "demi", Batches: 1, State: inventory.StepReady, After: []string{"espagnole", "beef-stock"},
			Uses: []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}}},
	}
	want := "Demi-glace — ready after steps 1 and 2 (uses 8 cups espagnole, 8 cups beef stock)"
	if got := stepLine(steps, 2, items); got != want {
		t.Errorf("after two steps:\n got %q\nwant %q", got, want)
	}
}

func TestCLI_StatusEspagnoleChain(t *testing.T) {
	c := newCLI(t)
	c.ok("batch", "set", "beef", "--yield", "16", "--input", "onion=2", "--input", "carrot=2", "--input", "celery=2")
	c.ok("batch", "set", "espagnole", "--yield", "12", "--input", "beef=8", "--input", "onion=1", "--input", "carrot=1", "--input", "celery=1")
	c.ok("batch", "set", "demi", "--yield", "32", "--input", "espagnole=8", "--input", "beef=8")
	for _, kv := range [][2]string{{"beef", "6"}, {"demi", "3"}, {"chicken", "8"}, {"onion", "9"}, {"carrot", "9"}, {"celery", "9"}} {
		c.ok("set", kv[0], kv[1])
	}
	c.ok("min", "beef", "8")
	c.ok("min", "demi", "4")
	c.ok("min", "chicken", "8")
	c.ok("have", "parsley")
	c.ok("have", "thyme")
	out := c.ok("status")
	for _, want := range []string{
		"beef stock      6 cups    8      ▼ below minimum\nespagnole       0 cups    —\ndemi-glace",
		"1. Beef stock ×2 — ready to make",
		"2. Espagnole — ready after step 1",
		"3. Demi-glace — ready after steps 1 and 2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
