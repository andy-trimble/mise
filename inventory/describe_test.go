package inventory

import "testing"

func layoutItems() []Item {
	min8 := 8.0
	return []Item{
		{Name: "beef-stock", Kind: KindProduct, Unit: "cups", OnHand: 10, Min: &min8},
		{Name: "espagnole", Kind: KindProduct, Unit: "cups"},
		{Name: "demi", Kind: KindProduct, Unit: "tbsp"},
		{Name: "chicken-stock", Kind: KindProduct, Unit: "cups"},
		{Name: "onion", Kind: KindIngredient},
		{Name: "carrot", Kind: KindIngredient},
		{Name: "celery", Kind: KindIngredient},
		{Name: "parsley", Kind: KindHerb, Unit: "bunch"},
		{Name: "thyme", Kind: KindHerb, Unit: "bunch"},
	}
}

func mp(n float64) []Qty {
	return []Qty{{Item: "onion", Amount: n}, {Item: "carrot", Amount: n}, {Item: "celery", Amount: n}}
}

func TestStepView(t *testing.T) {
	items := layoutItems()
	beef := Step{Product: "beef-stock", Batches: 1, State: StepReady, Uses: mp(2)}
	noDefEsp := Step{Product: "espagnole", Batches: 1, State: StepNoBatchDef}
	cases := []struct {
		name  string
		steps []Step // the step under test is last
		want  StepText
	}{
		{"ready x2", []Step{{Product: "beef-stock", Batches: 2, State: StepReady, Uses: mp(4)}},
			StepText{"✓", "ready", "uses 4 onions, 4 carrots, 4 celery"}},
		{"ready after two", []Step{beef,
			{Product: "espagnole", Batches: 1, State: StepReady, Uses: []Qty{{Item: "beef-stock", Amount: 8}}, After: []string{"beef-stock"}},
			{Product: "demi", Batches: 1, State: StepReady, After: []string{"espagnole", "beef-stock"},
				Uses: []Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}}}},
			StepText{"✓", "ready after 1 and 2", "uses 8 cups espagnole, 8 cups beef stock"}},
		{"below min", []Step{{Product: "demi", Batches: 1, State: StepReadyBelowMin,
			Uses: []Qty{{Item: "beef-stock", Amount: 8}}, Leaves: []Qty{{Item: "beef-stock", Amount: 2}}}},
			StepText{"!", "ready, but leaves beef stock below its minimum", "uses 8 cups beef stock · leaves 2 cups (min 8)"}},
		{"short with herbs", []Step{{Product: "beef-stock", Batches: 1, State: StepShort, Uses: mp(2),
			Missing: []Qty{{Item: "celery", Amount: 2}, {Item: "parsley", Amount: 1}, {Item: "thyme", Amount: 1}}}},
			StepText{"✗", "short", "need 2 more celery, parsley, thyme"}},
		{"short plural", []Step{{Product: "chicken-stock", Batches: 1, State: StepShort, Uses: mp(2),
			Missing: []Qty{{Item: "onion", Amount: 2}, {Item: "carrot", Amount: 1}}}},
			StepText{"✗", "short", "need 2 more onions, 1 more carrot"}},
		{"waiting on earlier step, herb out", []Step{beef, {Product: "demi", Batches: 1, State: StepBlocked,
			Uses:    []Qty{{Item: "beef-stock", Amount: 8}},
			Missing: []Qty{{Item: "beef-stock", Amount: 4}, {Item: "thyme", Amount: 1}}}},
			StepText{"✗", "waiting on 1", "also need thyme"}},
		{"waiting with no earlier step", []Step{{Product: "demi", Batches: 1, State: StepBlocked,
			Uses: []Qty{{Item: "beef-stock", Amount: 8}}, Missing: []Qty{{Item: "beef-stock", Amount: 4}}}},
			StepText{"✗", "waiting on beef stock", "a batch uses 8 cups beef stock, you have 4 cups"}},
		{"waiting, short a carrot", []Step{{Product: "demi", Batches: 1, State: StepBlocked,
			Uses:    []Qty{{Item: "beef-stock", Amount: 8}, {Item: "carrot", Amount: 1}},
			Missing: []Qty{{Item: "beef-stock", Amount: 4}, {Item: "carrot", Amount: 1}}}},
			StepText{"✗", "waiting on beef stock", "a batch uses 8 cups beef stock, you have 4 cups · also need 1 more carrot"}},
		{"waiting on two products", []Step{{Product: "demi", Batches: 1, State: StepBlocked,
			Uses:    []Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}},
			Missing: []Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 2}}}},
			StepText{"✗", "waiting on espagnole and beef stock",
				"a batch uses 8 cups espagnole (you have 0 cups) and 8 cups beef stock (you have 6 cups)"}},
		{"waiting on a no-recipe step", []Step{noDefEsp, {Product: "demi", Batches: 1, State: StepBlocked,
			Uses: []Qty{{Item: "espagnole", Amount: 8}}, Missing: []Qty{{Item: "espagnole", Amount: 8}}}},
			StepText{"✗", "waiting on 1", "a batch uses 8 cups espagnole, you have 0 cups"}},
		{"no def", []Step{{Product: "chicken-stock", Batches: 1, State: StepNoBatchDef}},
			StepText{"?", "no batch recipe", "run: mise batch set chicken-stock --yield N --input ITEM=N ..."}},
	}
	for _, c := range cases {
		if got := DescribeStep(c.steps, len(c.steps)-1, items); got != c.want {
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
	steps := []Step{
		{Product: "beef-stock", Batches: 2, State: StepShort, Uses: mp(2),
			Missing: []Qty{{Item: "onion", Amount: 1}, {Item: "celery", Amount: 2}, {Item: "thyme", Amount: 1}}},
		{Product: "espagnole", Batches: 1, State: StepBlocked, Uses: []Qty{{Item: "celery", Amount: 1}}},
		{Product: "demi", Batches: 1, State: StepBlocked},
	}
	if got, want := Summary(Status{Items: items, Steps: steps}), "4 batches to make · buy 1 onion, 3 celery, thyme"; got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	for i := range items {
		items[i].OnHand = 9
	}
	one := []Step{{Product: "beef-stock", Batches: 1, State: StepReady, Uses: mp(2)}}
	if got, want := Summary(Status{Items: items, Steps: one}), "1 batch to make · nothing to buy"; got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	if got := Summary(Status{Items: items}); got != "Nothing to make — everything is at or above its minimum." {
		t.Errorf("no steps: %q", got)
	}
}

func TestSummaryLine_NoBatchRecipe(t *testing.T) {
	items := layoutItems()
	for i := range items {
		items[i].OnHand = 9
	}
	noBeef := Step{Product: "beef-stock", Batches: 1, State: StepNoBatchDef}
	noChicken := Step{Product: "chicken-stock", Batches: 1, State: StepNoBatchDef}
	ready := Step{Product: "demi", Batches: 1, State: StepReady}
	cases := []struct {
		steps []Step
		want  string
	}{
		{[]Step{noBeef}, "Can't plan yet · beef stock needs a batch recipe"},
		{[]Step{noBeef, noChicken}, "Can't plan yet · beef stock and chicken stock need batch recipes"},
		{[]Step{noBeef, ready}, "1 batch to make · nothing to buy · beef stock needs a batch recipe"},
	}
	for _, c := range cases {
		if got := Summary(Status{Items: items, Steps: c.steps}); got != c.want {
			t.Errorf("\n got %q\nwant %q", got, c.want)
		}
	}
}
