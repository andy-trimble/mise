package main

import (
	"strings"
	"testing"
)

func TestCLI_Settings(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("min", "beef", "8"); strings.TrimSpace(out) != "beef stock minimum: 8 cups" {
		t.Errorf("min: %q", out)
	}
	c.ok("batch", "set", "beef", "--yield", "16", "--input", "onion=2", "--input", "carrot=2", "--input", "celery=2")
	want := "beef stock batch: yields 16 cups, uses 2 onions, 2 carrots, 2 celery"
	if out := c.ok("batch", "show", "beef"); strings.TrimSpace(out) != want {
		t.Errorf("batch show: %q", out)
	}
	if out := c.ok("batch", "show", "chicken"); strings.TrimSpace(out) != "no batch recipe set for chicken stock" {
		t.Errorf("batch show chicken: %q", out)
	}
	if out := c.ok("recipe", "add", "french onion", "--stock", "beef"); strings.TrimSpace(out) != "added french onion: 2 cups beef stock, 1 tbsp demi-glace" {
		t.Errorf("recipe add: %q", out)
	}
	if out := c.ok("recipe", "list"); !strings.Contains(out, "french onion") {
		t.Errorf("recipe list: %q", out)
	}
	if out := c.ok("recipe", "remove", "french onion"); strings.TrimSpace(out) != "removed french onion" {
		t.Errorf("recipe remove: %q", out)
	}
	if _, errs, code := c.run("recipe", "remove", "french onion"); code != 1 || !strings.Contains(errs, `unknown recipe "french onion"`) {
		t.Errorf("second remove: code %d stderr %q", code, errs)
	}
}

func TestCLI_SettingsErrors(t *testing.T) {
	c := newCLI(t)
	if _, errs, code := c.run("min", "beef", "-1"); code != 1 || !strings.HasPrefix(errs, "mise: ") {
		t.Errorf("min -1: %d %q", code, errs)
	}
	if _, errs, code := c.run("recipe", "add", "x"); code != 2 || !strings.Contains(errs, "--stock") {
		t.Errorf("recipe add without stock: %d %q", code, errs)
	}
	if _, _, code := c.run("frobnicate"); code != 2 {
		t.Errorf("unknown command exit %d", code)
	}
	if _, _, code := c.run(); code != 2 {
		t.Errorf("no command exit %d", code)
	}
}
