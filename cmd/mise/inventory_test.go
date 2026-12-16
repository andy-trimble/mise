package main

import (
	"strings"
	"testing"
)

func TestCLI_MadeCookedUndoLog(t *testing.T) {
	c := sketch(t)
	if out := c.ok("made", "beef", "--yield", "12"); strings.TrimSpace(out) != "made beef stock (12 cups)" {
		t.Errorf("made: %q", out)
	}
	c.ok("recipe", "add", "risotto", "--stock", "chicken")
	if out := c.ok("cooked", "risotto"); !strings.HasPrefix(out, "cooked risotto") {
		t.Errorf("cooked: %q", out)
	}
	log := c.ok("log")
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if !strings.Contains(lines[0], "cooked risotto") || !strings.Contains(lines[0], "-2 cups chicken stock") ||
		!strings.Contains(lines[1], "made beef stock (12 cups)") || !strings.Contains(lines[1], "+12 cups beef stock") {
		t.Errorf("log:\n%s", log)
	}
	if out := c.ok("undo"); strings.TrimSpace(out) != "undid: cooked risotto" {
		t.Errorf("undo: %q", out)
	}
	log = c.ok("log", "-n", "1")
	if strings.Count(log, "\n") != 1 || !strings.Contains(log, "(undone)") {
		t.Errorf("log -n 1:\n%s", log)
	}
	if out := c.ok("add", "onion", "-1"); strings.TrimSpace(out) != "used 1 onion" {
		t.Errorf("add -1: %q", out)
	}
}

func TestCLI_BadInput(t *testing.T) {
	c := newCLI(t)
	if _, errs, code := c.run("add", "leek", "2"); code != 1 || !strings.Contains(errs, `unknown item "leek"`) {
		t.Errorf("add leek: %d %q", code, errs)
	}
	if _, errs, code := c.run("set", "onion", "two"); code != 1 || !strings.Contains(errs, "not a number") {
		t.Errorf("set two: %d %q", code, errs)
	}
	if _, errs, code := c.run("undo"); code != 1 || errs != "mise: nothing to undo\n" {
		t.Errorf("undo: %d %q", code, errs)
	}
	if _, errs, code := c.run("made", "chicken"); code != 1 || !strings.Contains(errs, "mise batch set") {
		t.Errorf("made without def: %d %q", code, errs)
	}
	if out := c.ok("log"); strings.TrimSpace(out) != "no changes yet" {
		t.Errorf("log should be empty: %q", out)
	}
}

func TestCLI_NegativeWarning(t *testing.T) {
	c := newCLI(t)
	c.ok("recipe", "add", "risotto", "--stock", "chicken")
	c.ok("set", "chicken", "1")
	c.ok("set", "demi", "3")
	_, errs, code := c.run("cooked", "risotto")
	if code != 0 || !strings.Contains(errs, "chicken stock is now -1 cups — fix with: mise set chicken-stock <amount>") {
		t.Errorf("code %d stderr %q", code, errs)
	}
}
