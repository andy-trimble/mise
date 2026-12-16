package main

import (
	"strings"
	"testing"
)

func TestCLI_BatchList(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("batch", "list"); strings.TrimSpace(out) != "no batches yet — set one with: mise batch set <product> --yield N --input ITEM=N ..." {
		t.Errorf("empty list: %q", out)
	}
	// Set out of display order; list should come back in display order.
	c.ok("batch", "set", "chicken", "--yield", "16", "--input", "onion=2")
	c.ok("batch", "set", "demi", "--yield", "32", "--input", "espagnole=8", "--input", "beef=8")
	c.ok("batch", "set", "beef", "--yield", "16", "--input", "onion=2", "--input", "carrot=2", "--input", "celery=2")
	want := "beef stock batch: yields 16 cups, uses 2 onions, 2 carrots, 2 celery\n" +
		"demi-glace batch: yields 32 tbsp, uses 8 cups espagnole, 8 cups beef stock\n" +
		"chicken stock batch: yields 16 cups, uses 2 onions\n"
	if out := c.ok("batch", "list"); out != want {
		t.Errorf("list:\n got %q\nwant %q", out, want)
	}
	if _, _, code := c.run("batch", "list", "extra"); code != 2 {
		t.Errorf("extra argument: exit %d, want 2", code)
	}
	if _, errs, _ := c.run("help"); !strings.Contains(errs, "batch list") {
		t.Errorf("help doesn't mention batch list")
	}
}
