package main

import (
	"strings"
	"testing"
)

func realCLI(t *testing.T) *cli {
	c := newCLI(t)
	c.ok("batch", "set", "beef", "--yield", "8", "--input", "onion=1", "--input", "carrot=2", "--input", "celery=2")
	c.ok("batch", "set", "espagnole", "--yield", "2", "--input", "beef=3", "--input", "onion=0.5", "--input", "carrot=1", "--input", "celery=1")
	c.ok("batch", "set", "demi", "--yield", "32", "--input", "espagnole=2", "--input", "beef=2")
	for _, kv := range [][2]string{{"beef", "4"}, {"chicken", "4"}, {"onion", "1"}, {"carrot", "3"}} {
		c.ok("set", kv[0], kv[1])
	}
	c.ok("min", "beef", "2")
	c.ok("min", "chicken", "2")
	c.ok("min", "demi", "4")
	c.ok("have", "parsley")
	c.ok("have", "thyme")
	return c
}

func TestCLI_Shopping(t *testing.T) {
	c := realCLI(t)
	want := "To make everything on the make-next list, buy:\n" +
		"  1 onion (0.5 needed)\n" +
		"  3 celery\n"
	if out := c.ok("shopping"); out != want {
		t.Errorf("\n got %q\nwant %q", out, want)
	}
}

func TestCLI_ShoppingNothing(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("shopping"); strings.TrimSpace(out) != "Nothing to buy — you have the vegetables and herbs for everything on the make-next list." {
		t.Errorf("got %q", out)
	}
}

func TestCLI_ShoppingNotCounted(t *testing.T) {
	c := realCLI(t)
	c.ok("set", "chicken", "0")
	out := c.ok("shopping")
	if !strings.Contains(out, "Not counted: chicken stock (batch recipe not set).") {
		t.Errorf("got %q", out)
	}
	if _, errs, _ := c.run("help"); !strings.Contains(errs, "shopping") {
		t.Error("help doesn't mention shopping")
	}
}
