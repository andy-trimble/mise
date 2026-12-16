package main

import (
	"strings"
	"testing"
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
