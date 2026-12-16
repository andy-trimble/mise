package main

import "testing"

func TestCLI_RejectsNonFiniteFlags(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{
		{"batch", "set", "beef", "--yield", "Inf", "--input", "onion=2"},
		{"batch", "set", "beef", "--yield", "NaN"},
		{"recipe", "add", "soup", "--stock", "beef", "--cups", "Inf"},
		{"recipe", "add", "soup", "--stock", "beef", "--demi", "NaN"},
	} {
		if _, errs, code := c.run(args...); code == 0 {
			t.Errorf("%v: accepted (stderr %q)", args, errs)
		}
	}
	if out := c.ok("recipe", "list"); out != "no recipes yet — add one with: mise recipe add <name> --stock beef|chicken\n" {
		t.Errorf("recipe stored: %q", out)
	}
}
