package main

import (
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func TestCLI_HelpAndErrorsMentionEspagnole(t *testing.T) {
	c := newCLI(t)
	if _, errs, _ := c.run("help"); !strings.Contains(errs, "Products: beef, espagnole, demi, chicken.") {
		t.Errorf("help: %q", errs)
	}
	if _, errs, code := c.run("made"); code != 2 || !strings.Contains(errs, "espagnole") {
		t.Errorf("made with no product: %d %q", code, errs)
	}
}

func TestStatusLines_BlockedOnTwoProducts(t *testing.T) {
	items := []inventory.Item{
		{Name: "beef-stock", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "espagnole", Kind: inventory.KindProduct, Unit: "cups"},
		{Name: "demi", Kind: inventory.KindProduct, Unit: "tbsp"},
	}
	s := inventory.Step{Product: "demi", Batches: 1, State: inventory.StepBlocked,
		Uses:    []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 8}},
		Missing: []inventory.Qty{{Item: "espagnole", Amount: 8}, {Item: "beef-stock", Amount: 2}}}
	want := "Demi-glace — make espagnole and beef stock first: a batch uses 8 cups espagnole (you have 0 cups) and 8 cups beef stock (you have 6 cups)."
	if got := stepLine([]inventory.Step{s}, 0, items); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

func TestCLI_NoMinimumHintIgnoresEspagnole(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("status"); !strings.Contains(out, "no minimum set") {
		t.Errorf("fresh DB should show the hint:\n%s", out)
	}
	c.ok("min", "beef", "8")
	c.ok("min", "demi", "4")
	c.ok("min", "chicken", "8")
	if out := c.ok("status"); strings.Contains(out, "no minimum set") {
		t.Errorf("only espagnole lacks a minimum; hint should be gone:\n%s", out)
	}
}
