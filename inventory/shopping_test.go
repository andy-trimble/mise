package inventory

import (
	"reflect"
	"testing"
)

// The user's real state on 2026-12-16: demi below minimum, nothing else.
func realState() *chain {
	c := chainFixture().set("beef-stock", 4, f(2)).set("espagnole", 0, nil).set("demi", 0, f(4)).set("chicken-stock", 4, f(2)).
		set("onion", 1, nil).set("carrot", 3, nil).set("celery", 0, nil)
	c.defs["beef-stock"] = BatchDef{Product: "beef-stock", Yield: 8, Inputs: []Qty{{"onion", 1}, {"carrot", 2}, {"celery", 2}}}
	c.defs["chicken-stock"] = BatchDef{Product: "chicken-stock", Yield: 8, Inputs: []Qty{{"onion", 1}, {"carrot", 2}, {"celery", 2}}}
	c.defs["espagnole"] = BatchDef{Product: "espagnole", Yield: 2, Inputs: []Qty{{"beef-stock", 3}, {"onion", 0.5}, {"carrot", 1}, {"celery", 1}}}
	c.defs["demi"] = BatchDef{Product: "demi", Yield: 32, Inputs: []Qty{{"espagnole", 2}, {"beef-stock", 2}}}
	return c
}

func (c *chain) list() []Item {
	var items []Item
	for _, n := range []string{"beef-stock", "espagnole", "demi", "chicken-stock", "onion", "carrot", "celery"} {
		items = append(items, *c.items[n])
	}
	return items
}

func TestShopping_RealState(t *testing.T) {
	c := realState()
	got := Shopping(c.list(), Plan(c.list(), c.defs))
	want := []Purchase{{Item: "onion", Need: 0.5, Buy: 1}, {Item: "celery", Need: 3, Buy: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestShopping_NothingToBuy(t *testing.T) {
	c := realState().set("onion", 5, nil).set("carrot", 5, nil).set("celery", 5, nil)
	if got := Shopping(c.list(), Plan(c.list(), c.defs)); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestShopping_IncludesVegetableMinimum(t *testing.T) {
	c := realState().set("carrot", 3, f(4))
	got := Shopping(c.list(), Plan(c.list(), c.defs))
	want := []Purchase{{Item: "onion", Need: 0.5, Buy: 1}, {Item: "carrot", Need: 4, Buy: 4}, {Item: "celery", Need: 3, Buy: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestShopping_VegetableMinimumAloneCounts(t *testing.T) {
	c := realState().set("demi", 10, f(4)).set("onion", 1, f(3))
	got := Shopping(c.list(), Plan(c.list(), c.defs))
	want := []Purchase{{Item: "onion", Need: 2, Buy: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
