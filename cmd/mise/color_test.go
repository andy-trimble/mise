package main

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/inventory/sqlite"
)

func TestPainter(t *testing.T) {
	on, off := painter{true}, painter{false}
	cases := []struct{ got, want string }{
		{on.red("x"), "\x1b[31mx\x1b[0m"},
		{on.green("x"), "\x1b[32mx\x1b[0m"},
		{on.yellow("x"), "\x1b[33mx\x1b[0m"},
		{on.dim("x"), "\x1b[2mx\x1b[0m"},
		{on.bold("x"), "\x1b[1mx\x1b[0m"},
		{off.red("x"), "x"},
		{off.bold("x"), "x"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestColorEnabled(t *testing.T) {
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	if !colorAllowed(false, env(nil)) {
		t.Error("allowed by default")
	}
	if colorAllowed(false, env(map[string]string{"NO_COLOR": "1"})) {
		t.Error("NO_COLOR=1 should disable")
	}
	if colorAllowed(false, env(map[string]string{"NO_COLOR": "anything"})) {
		t.Error("any non-empty NO_COLOR should disable")
	}
	if colorAllowed(false, env(map[string]string{"TERM": "dumb"})) {
		t.Error("TERM=dumb should disable")
	}
	if colorAllowed(true, env(nil)) {
		t.Error("--no-color should disable")
	}
	if colorEnabled(&bytes.Buffer{}, false, env(nil)) {
		t.Error("a buffer is not a terminal")
	}
}

func TestCLI_StatusPlainWhenPiped(t *testing.T) {
	c := realCLI(t)
	if out := c.ok("status"); strings.Contains(out, "\x1b") {
		t.Errorf("escape codes in piped output:\n%q", out)
	}
	if out, errs, code := c.run("--no-color", "status"); code != 0 || strings.Contains(out, "\x1b") {
		t.Errorf("--no-color: exit %d %q", code, errs)
	}
	if _, errs, _ := c.run("help"); !strings.Contains(errs, "--no-color") {
		t.Error("help doesn't mention --no-color")
	}
}

func TestStatus_ColorKeepsLayout(t *testing.T) {
	c := sketch(t)
	c.ok("out", "thyme")
	plain := c.ok("status")

	st, err := sqlite.Open(c.db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var out bytes.Buffer
	e := &env{ctx: context.Background(), svc: &inventory.Service{Store: st}, stdout: &out, stderr: io.Discard, paint: painter{true}}
	if err := cmdStatus(e, nil); err != nil {
		t.Fatal(err)
	}
	colored := out.String()
	for _, want := range []string{"\x1b[31m▼ below minimum\x1b[0m", "\x1b[31mout\x1b[0m", "\x1b[32mhave\x1b[0m", "\x1b[1mMAKE NEXT\x1b[0m", "\x1b[31m✗\x1b[0m"} {
		if !strings.Contains(colored, want) {
			t.Errorf("colored output missing %q", want)
		}
	}
	if stripped := regexp.MustCompile("\x1b\\[[0-9]+m").ReplaceAllString(colored, ""); stripped != plain {
		t.Errorf("color changed the layout:\n%s\n---\n%s", stripped, plain)
	}
}
