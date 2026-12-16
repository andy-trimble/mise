package inventory

import (
	"reflect"
	"testing"
)

func f(v float64) *float64 { return &v }

type fx struct {
	items map[string]*Item
	defs  map[string]BatchDef
}

// fixture builds the six seeded items (all 0, no minimum) plus default batch defs.
func fixture() *fx {
	x := &fx{items: map[string]*Item{}, defs: map[string]BatchDef{}}
	for _, it := range []Item{
		{Name: "beef-stock", Kind: KindProduct, Unit: "cups"},
		{Name: "chicken-stock", Kind: KindProduct, Unit: "cups"},
		{Name: "demi", Kind: KindProduct, Unit: "tbsp"},
		{Name: "onion", Kind: KindIngredient},
		{Name: "carrot", Kind: KindIngredient},
		{Name: "celery", Kind: KindIngredient},
	} {
		it := it
		x.items[it.Name] = &it
	}
	mirepoix := []Qty{{"onion", 2}, {"carrot", 2}, {"celery", 2}}
	x.defs["beef-stock"] = BatchDef{Product: "beef-stock", Yield: 16, Inputs: mirepoix}
	x.defs["chicken-stock"] = BatchDef{Product: "chicken-stock", Yield: 16, Inputs: mirepoix}
	x.defs["demi"] = BatchDef{Product: "demi", Yield: 32, Inputs: []Qty{{"beef-stock", 8}, {"onion", 1}, {"carrot", 1}, {"celery", 1}}}
	return x
}

func (x *fx) set(name string, onHand float64, min *float64) *fx {
	x.items[name].OnHand = onHand
	x.items[name].Min = min
	return x
}

func (x *fx) veg(o, c, s float64) *fx {
	x.items["onion"].OnHand, x.items["carrot"].OnHand, x.items["celery"].OnHand = o, c, s
	return x
}

func (x *fx) plan() []Step {
	var items []Item
	for _, n := range []string{"beef-stock", "chicken-stock", "demi", "onion", "carrot", "celery"} {
		items = append(items, *x.items[n])
	}
	return Plan(items, x.defs)
}

func atMin(x *fx) *fx {
	return x.set("beef-stock", 8, f(8)).set("chicken-stock", 8, f(8)).set("demi", 4, f(4))
}

func TestPlan_NothingBelowMinimum(t *testing.T) {
	x := fixture().set("beef-stock", 10, f(8)).set("chicken-stock", 10, f(8)).set("demi", 5, f(4))
	if s := x.plan(); len(s) != 0 {
		t.Fatalf("want no steps, got %+v", s)
	}
}

func TestPlan_SingleReady(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 2, f(8)).veg(3, 3, 3)
	want := []Step{{Product: "chicken-stock", Batches: 1, State: StepReady,
		Uses: []Qty{{"onion", 2}, {"carrot", 2}, {"celery", 2}}}}
	if got := x.plan(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestPlan_ShortVegetables(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 2, f(8)).veg(3, 1, 3)
	s := x.plan()
	if len(s) != 1 || s[0].State != StepShort || !reflect.DeepEqual(s[0].Missing, []Qty{{"carrot", 1}}) {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_MultipleBatchesForOwnDeficit(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 0, f(20)).veg(9, 9, 9)
	s := x.plan()
	if len(s) != 1 || s[0].Batches != 2 || s[0].State != StepReady ||
		!reflect.DeepEqual(s[0].Uses, []Qty{{"onion", 4}, {"carrot", 4}, {"celery", 4}}) {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_DemiNeedsBeefFirst(t *testing.T) {
	x := fixture().set("beef-stock", 6, f(8)).set("demi", 3, f(4)).set("chicken-stock", 14, f(8)).veg(3, 3, 4)
	s := x.plan()
	if len(s) != 2 {
		t.Fatalf("want 2 steps, got %+v", s)
	}
	if s[0].Product != "beef-stock" || s[0].Batches != 1 || s[0].State != StepReady {
		t.Errorf("step 0: %+v", s[0])
	}
	if s[1].Product != "demi" || s[1].Batches != 1 || s[1].State != StepReady || !reflect.DeepEqual(s[1].After, []string{"beef-stock"}) {
		t.Errorf("step 1: %+v", s[1])
	}
}

func TestPlan_TwoBeefBatchesForDemiPlusMin(t *testing.T) {
	x := fixture().set("beef-stock", 0, f(8)).set("demi", 0, f(4)).set("chicken-stock", 8, f(8)).veg(9, 9, 9)
	d := x.defs["beef-stock"]
	d.Yield = 10
	x.defs["beef-stock"] = d
	s := x.plan()
	if len(s) != 2 || s[0].Product != "beef-stock" || s[0].Batches != 2 || s[0].State != StepReady ||
		s[1].Product != "demi" || s[1].State != StepReady {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_SharedVegetablesAcrossSteps(t *testing.T) {
	x := fixture().set("beef-stock", 6, f(8)).set("demi", 3, f(4)).set("chicken-stock", 14, f(8)).veg(2, 2, 2)
	s := x.plan()
	if len(s) != 2 || s[0].State != StepReady || s[1].State != StepShort ||
		!reflect.DeepEqual(s[1].Missing, []Qty{{"onion", 1}, {"carrot", 1}, {"celery", 1}}) {
		t.Fatalf("got %+v", s)
	}
}

func demiNoOnion(x *fx) *fx {
	x.defs["demi"] = BatchDef{Product: "demi", Yield: 32, Inputs: []Qty{{"beef-stock", 8}, {"carrot", 1}, {"celery", 1}}}
	return x
}

func TestPlan_BeefShortDemiReadyBelowMin(t *testing.T) {
	x := demiNoOnion(fixture()).set("beef-stock", 10, f(8)).set("demi", 3, f(4)).set("chicken-stock", 8, f(8)).veg(0, 3, 3)
	s := x.plan()
	if len(s) != 2 {
		t.Fatalf("want 2 steps, got %+v", s)
	}
	if s[0].Product != "beef-stock" || s[0].State != StepShort || !reflect.DeepEqual(s[0].Missing, []Qty{{"onion", 2}}) {
		t.Errorf("step 0: %+v", s[0])
	}
	if s[1].Product != "demi" || s[1].State != StepReadyBelowMin || !reflect.DeepEqual(s[1].Leaves, []Qty{{"beef-stock", 2}}) {
		t.Errorf("step 1: %+v", s[1])
	}
}

func TestPlan_DemiBlockedWithoutEnoughBeef(t *testing.T) {
	x := demiNoOnion(fixture()).set("beef-stock", 4, f(8)).set("demi", 3, f(4)).set("chicken-stock", 8, f(8)).veg(0, 3, 3)
	s := x.plan()
	if len(s) != 2 || s[1].Product != "demi" || s[1].State != StepBlocked || !reflect.DeepEqual(s[1].Missing, []Qty{{"beef-stock", 4}}) {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_NoBatchDef(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 2, f(8))
	delete(x.defs, "chicken-stock")
	s := x.plan()
	if len(s) != 1 || s[0].Product != "chicken-stock" || s[0].State != StepNoBatchDef {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_OrderByFractionBelowMin(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 2, f(8)).set("beef-stock", 6, f(8)).veg(9, 9, 9)
	s := x.plan()
	if len(s) != 2 || s[0].Product != "chicken-stock" || s[1].Product != "beef-stock" {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_NoMinimumIsNeverATarget(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", 0, nil)
	if s := x.plan(); len(s) != 0 {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_NegativeOnHand(t *testing.T) {
	x := atMin(fixture()).set("chicken-stock", -2, f(8)).veg(9, 9, 9)
	s := x.plan()
	if len(s) != 1 || s[0].Batches != 1 {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_DoesNotMutateInputs(t *testing.T) {
	x := fixture().set("beef-stock", 6, f(8)).set("demi", 3, f(4)).veg(3, 3, 4)
	var items []Item
	for _, n := range []string{"beef-stock", "chicken-stock", "demi", "onion", "carrot", "celery"} {
		items = append(items, *x.items[n])
	}
	before := append([]Item(nil), items...)
	Plan(items, x.defs)
	if !reflect.DeepEqual(items, before) {
		t.Fatal("Plan mutated items")
	}
}

func TestPlan_BlockedAlsoListsMissingVegetables(t *testing.T) {
	x := demiNoOnion(fixture()).set("beef-stock", 4, f(8)).set("demi", 3, f(4)).set("chicken-stock", 8, f(8)).veg(0, 0, 3)
	s := x.plan()
	want := []Qty{{"beef-stock", 4}, {"carrot", 1}}
	if len(s) != 2 || s[1].State != StepBlocked || !reflect.DeepEqual(s[1].Missing, want) {
		t.Fatalf("got %+v", s)
	}
}

// chainFixture: beef → espagnole → demi, plus a separate chicken stock.
func chainFixture() *chain {
	c := &chain{items: map[string]*Item{}, defs: map[string]BatchDef{}}
	for _, it := range []Item{
		{Name: "beef-stock", Kind: KindProduct, Unit: "cups"},
		{Name: "espagnole", Kind: KindProduct, Unit: "cups"},
		{Name: "demi", Kind: KindProduct, Unit: "tbsp"},
		{Name: "chicken-stock", Kind: KindProduct, Unit: "cups"},
		{Name: "onion", Kind: KindIngredient},
		{Name: "carrot", Kind: KindIngredient},
		{Name: "celery", Kind: KindIngredient},
	} {
		it := it
		c.items[it.Name] = &it
	}
	mp := func(n float64) []Qty { return []Qty{{"onion", n}, {"carrot", n}, {"celery", n}} }
	c.defs["beef-stock"] = BatchDef{Product: "beef-stock", Yield: 16, Inputs: mp(2)}
	c.defs["chicken-stock"] = BatchDef{Product: "chicken-stock", Yield: 16, Inputs: mp(2)}
	c.defs["espagnole"] = BatchDef{Product: "espagnole", Yield: 12, Inputs: append([]Qty{{"beef-stock", 8}}, mp(1)...)}
	c.defs["demi"] = BatchDef{Product: "demi", Yield: 32, Inputs: []Qty{{"espagnole", 8}, {"beef-stock", 8}}}
	return c
}

type chain struct {
	items map[string]*Item
	defs  map[string]BatchDef
}

func (c *chain) set(name string, onHand float64, min *float64) *chain {
	c.items[name].OnHand, c.items[name].Min = onHand, min
	return c
}

func (c *chain) plan() []Step {
	var items []Item
	for _, n := range []string{"beef-stock", "espagnole", "demi", "chicken-stock", "onion", "carrot", "celery"} {
		items = append(items, *c.items[n])
	}
	return Plan(items, c.defs)
}

func chainState() *chain {
	return chainFixture().set("beef-stock", 6, f(8)).set("demi", 3, f(4)).set("chicken-stock", 8, f(8)).
		set("onion", 9, nil).set("carrot", 9, nil).set("celery", 9, nil)
}

func TestPlan_EspagnoleChain(t *testing.T) {
	s := chainState().plan()
	if len(s) != 3 {
		t.Fatalf("want 3 steps, got %+v", s)
	}
	if s[0].Product != "beef-stock" || s[0].Batches != 2 || s[0].State != StepReady {
		t.Errorf("step 0: %+v", s[0])
	}
	if s[1].Product != "espagnole" || s[1].Batches != 1 || s[1].State != StepReady || !reflect.DeepEqual(s[1].After, []string{"beef-stock"}) {
		t.Errorf("step 1: %+v", s[1])
	}
	if s[2].Product != "demi" || s[2].State != StepReady || len(s[2].After) != 2 {
		t.Errorf("step 2: %+v", s[2])
	}
}

func TestPlan_EspagnoleNotNeededWithoutDemand(t *testing.T) {
	s := chainState().set("demi", 5, f(4)).plan()
	if len(s) != 1 || s[0].Product != "beef-stock" || s[0].Batches != 1 {
		t.Fatalf("got %+v", s)
	}
}

func TestPlan_InputWithoutBatchDefGetsStep(t *testing.T) {
	c := chainState().set("beef-stock", 30, f(8))
	delete(c.defs, "espagnole")
	s := c.plan()
	if len(s) != 2 {
		t.Fatalf("want 2 steps, got %+v", s)
	}
	if s[0].Product != "espagnole" || s[0].State != StepNoBatchDef {
		t.Errorf("step 0: %+v", s[0])
	}
	if s[1].Product != "demi" || s[1].State != StepBlocked || !reflect.DeepEqual(s[1].Missing, []Qty{{"espagnole", 8}}) {
		t.Errorf("step 1: %+v", s[1])
	}
}

// An old-style demi-glace batch (beef stock + vegetables, no espagnole) plans
// exactly as before the espagnole change and never suggests espagnole.
func TestPlan_OldStyleDemiNeverSuggestsEspagnole(t *testing.T) {
	c := chainState()
	c.defs["demi"] = BatchDef{Product: "demi", Yield: 32, Inputs: []Qty{{"beef-stock", 8}, {"onion", 1}, {"carrot", 1}, {"celery", 1}}}
	s := c.plan()
	if len(s) != 2 || s[0].Product != "beef-stock" || s[0].Batches != 1 || s[0].State != StepReady ||
		s[1].Product != "demi" || s[1].State != StepReady || !reflect.DeepEqual(s[1].After, []string{"beef-stock"}) {
		t.Fatalf("got %+v", s)
	}
}
