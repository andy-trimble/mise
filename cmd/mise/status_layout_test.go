package main

import (
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func layoutItems() []inventory.Item {
	min8 := 8.0
	return []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups", OnHand: 10, Min: &min8},
		{Name: "espagnole", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "demi", Kind: inventory.KindProduct, Unit: "tbsp"},
		{Name: "chicken-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "onion", Kind: inventory.KindIngredient},
		{Name: "carrot", Kind: inventory.KindIngredient},
		{Name: "celery", Kind: inventory.KindIngredient},
		{Name: "parsley", Kind: inventory.KindHerb, Unit: "bunch"},
		{Name: "thyme", Kind: inventory.KindHerb, Unit: "bunch"},
	}
}

func mp(n float64) []inventory.Qty {
	return []inventory.Qty{{Item: "onion", Amount: n}, {Item: "carrot", Amount: n}, {Item: "celery", Amount: n}}
}

func TestStepView(t *testing.T) {
	items := layoutItems()
	beef := inventory.Step{Product: "beef-stock", Batches: 1, State: inventory.StepReady, Uses: mp(2)}
	noDefEsp := inventory.Step{Product: "espagnole", Batches: 1, State: inventory.StepNoBatchDef}
	cases := []struct {
		name  string
		steps []inventory.Step // the step under test is last
		want  stepParts
	}{
		{"ready x2", []inventory.Step{{Product: "beef-stock", Batches: 2, State: inventory.StepReady, Uses: mp(4)}},
			stepParts{"✓", "ready", "uses 4 onions, 4 carrots, 4 celery"}},
		{"ready after two", []inventory.Step{beef,
			{Product: "espagnole", Batches: 1, State: inventory.StepReady, Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, After: []string{"beef-stock"}},
			{Product: "demi", Batches: 1, State: inventory.StepReady, After: []string{"espagnole", "beef-stock"},
				Uses: []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}}}},
			stepParts{"✓", "ready after 1 and 2", "uses 8 cups espagnole, 8 cups beef stock"}},
		{"below min", []inventory.Step{{Product: "demi", Batches: 1, State: inventory.StepReadyBelowMin,
			Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, Leaves: []inventory.Qty{{Item: "beef-stock", Amount: 2}}}},
			stepParts{"!", "ready, but leaves beef stock below its minimum", "uses 8 cups beef stock · leaves 2 cups (min 8)"}},
		{"short with herbs", []inventory.Step{{Product: "beef-stock", Batches: 1, State: inventory.StepShort, Uses: mp(2),
			Missing: []inventory.Qty{{Item: "celery", Amount: 2}, {Item: "parsley", Amount: 1}, {Item: "thyme", Amount: 1}}}},
			stepParts{"✗", "short", "need 2 more celery, parsley, thyme"}},
		{"short plural", []inventory.Step{{Product: "chicken-stock", Batches: 1, State: inventory.StepShort, Uses: mp(2),
			Missing: []inventory.Qty{{Item: "onion", Amount: 2}, {Item: "carrot", Amount: 1}}}},
			stepParts{"✗", "short", "need 2 more onions, 1 more carrot"}},
		{"waiting on earlier step, herb out", []inventory.Step{beef, {Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses:    []inventory.Qty{{Item: "beef-stock", Amount: 8}},
			Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}, {Item: "thyme", Amount: 1}}}},
			stepParts{"✗", "waiting on 1", "also need thyme"}},
		{"waiting with no earlier step", []inventory.Step{{Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses: []inventory.Qty{{Item: "beef-stock", Amount: 8}}, Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}}}},
			stepParts{"✗", "waiting on beef stock", "a batch uses 8 cups beef stock, you have 4 cups"}},
		{"waiting, short a carrot", []inventory.Step{{Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses:    []inventory.Qty{{Item: "beef-stock", Amount: 8}, {Item: "carrot", Amount: 1}},
			Missing: []inventory.Qty{{Item: "beef-stock", Amount: 4}, {Item: "carrot", Amount: 1}}}},
			stepParts{"✗", "waiting on beef stock", "a batch uses 8 cups beef stock, you have 4 cups · also need 1 more carrot"}},
		{"waiting on two products", []inventory.Step{{Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses:    []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}},
			Missing: []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 2}}}},
			stepParts{"✗", "waiting on espagnole and beef stock",
				"a batch uses 8 cups espagnole (you have 0 cups) and 8 cups beef stock (you have 6 cups)"}},
		{"waiting on a no-recipe step", []inventory.Step{noDefEsp, {Product: "demi", Batches: 1, State: inventory.StepBlocked,
			Uses: []inventory.Qty{{Item: "espagnole", Amount: 8}}, Missing: []inventory.Qty{{Item: "espagnole", Amount: 8}}}},
			stepParts{"✗", "waiting on 1", "a batch uses 8 cups espagnole, you have 0 cups"}},
		{"no def", []inventory.Step{{Product: "chicken-stock", Batches: 1, State: inventory.StepNoBatchDef}},
			stepParts{"?", "no batch recipe", "run: mise batch set chicken-stock --yield N --input ITEM=N ..."}},
	}
	for _, c := range cases {
		if got := stepView(c.steps, len(c.steps)-1, items); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestSummaryLine(t *testing.T) {
	items := layoutItems()
	for i := range items {
		switch items[i].Name {
		case "onion":
			items[i].OnHand = 1
		case "carrot":
			items[i].OnHand = 9
		case "parsley":
			items[i].OnHand = 1
		}
	}
	steps := []inventory.Step{
		{Product: "beef-stock", Batches: 2, State: inventory.StepShort, Uses: mp(2),
			Missing: []inventory.Qty{{Item: "onion", Amount: 1}, {Item: "celery", Amount: 2}, {Item: "thyme", Amount: 1}}},
		{Product: "espagnole", Batches: 1, State: inventory.StepBlocked, Uses: []inventory.Qty{{Item: "celery", Amount: 1}}},
		{Product: "demi", Batches: 1, State: inventory.StepBlocked},
	}
	if got, want := summaryLine(inventory.Status{Items: items, Steps: steps}), "4 batches to make · buy 1 onion, 3 celery, thyme"; got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	for i := range items {
		items[i].OnHand = 9
	}
	one := []inventory.Step{{Product: "beef-stock", Batches: 1, State: inventory.StepReady, Uses: mp(2)}}
	if got, want := summaryLine(inventory.Status{Items: items, Steps: one}), "1 batch to make · nothing to buy"; got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	if got := summaryLine(inventory.Status{Items: items}); got != "Nothing to make — everything is at or above its minimum." {
		t.Errorf("no steps: %q", got)
	}
}

func TestCLI_StatusSummaryFirst(t *testing.T) {
	c := sketch(t)
	out := c.ok("status")
	if first := strings.SplitN(out, "\n", 2)[0]; !strings.HasSuffix(first, "to make · buy 1 carrot") {
		t.Errorf("first line %q\n%s", first, out)
	}
}

func TestSummaryLine_NoBatchRecipe(t *testing.T) {
	items := layoutItems()
	for i := range items {
		items[i].OnHand = 9
	}
	noBeef := inventory.Step{Product: "beef-stock", Batches: 1, State: inventory.StepNoBatchDef}
	noChicken := inventory.Step{Product: "chicken-stock", Batches: 1, State: inventory.StepNoBatchDef}
	ready := inventory.Step{Product: "demi", Batches: 1, State: inventory.StepReady}
	cases := []struct {
		steps []inventory.Step
		want  string
	}{
		{[]inventory.Step{noBeef}, "Can't plan yet · beef stock needs a batch recipe"},
		{[]inventory.Step{noBeef, noChicken}, "Can't plan yet · beef stock and chicken stock need batch recipes"},
		{[]inventory.Step{noBeef, ready}, "1 batch to make · nothing to buy · beef stock needs a batch recipe"},
	}
	for _, c := range cases {
		if got := summaryLine(inventory.Status{Items: items, Steps: c.steps}); got != c.want {
			t.Errorf("\n got %q\nwant %q", got, c.want)
		}
	}
}
