package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

// cli runs mise against a temp database shared within one test.
type cli struct {
	t  *testing.T
	db string
}

func newCLI(t *testing.T) *cli {
	return &cli{t: t, db: filepath.Join(t.TempDir(), "m.db")}
}

func (c *cli) run(args ...string) (stdout, stderr string, code int) {
	c.t.Helper()
	var out, errb bytes.Buffer
	code = run(append([]string{"--db", c.db}, args...), &out, &errb, func(string) string { return "" })
	return out.String(), errb.String(), code
}

// ok runs and fails the test on a non-zero exit.
func (c *cli) ok(args ...string) string {
	c.t.Helper()
	out, errs, code := c.run(args...)
	if code != 0 {
		c.t.Fatalf("mise %v: exit %d, stderr %q", args, code, errs)
	}
	return out
}
