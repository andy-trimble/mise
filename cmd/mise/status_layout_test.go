package main

import (
	"strings"
	"testing"
)

func TestCLI_StatusSummaryFirst(t *testing.T) {
	c := sketch(t)
	out := c.ok("status")
	if first := strings.SplitN(out, "\n", 2)[0]; !strings.HasSuffix(first, "to make · buy 1 carrot") {
		t.Errorf("first line %q\n%s", first, out)
	}
}
