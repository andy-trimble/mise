package main

import (
	"strings"
	"testing"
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
	if first := strings.SplitN(out, "\n", 2)[0]; first != "Nothing to make — everything is at or above its minimum." {
		t.Errorf("first line %q", first)
	}
	if strings.Contains(out, "MAKE NEXT") {
		t.Errorf("MAKE NEXT with nothing to make:\n%s", out)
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
		"MAKE NEXT\n1 ✓ Beef stock         ready\n    uses 2 onions, 2 carrots, 2 celery\n",
		"2 ✓ Demi-glace         ready after 1\n    uses 8 cups beef stock, 1 onion, 1 carrot, 1 celery\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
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
		"1 ✓ Beef stock ×2      ready\n",
		"2 ✓ Espagnole          ready after 1\n",
		"3 ✓ Demi-glace         ready after 1 and 2\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
