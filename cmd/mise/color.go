package main

import (
	"io"
	"os"
)

// painter wraps text in ANSI color codes when on; otherwise it returns text unchanged.
type painter struct{ on bool }

func (p painter) wrap(code, s string) string {
	if !p.on {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p painter) red(s string) string    { return p.wrap("31", s) }
func (p painter) green(s string) string  { return p.wrap("32", s) }
func (p painter) yellow(s string) string { return p.wrap("33", s) }
func (p painter) dim(s string) string    { return p.wrap("2", s) }
func (p painter) bold(s string) string   { return p.wrap("1", s) }

// colorAllowed applies the --no-color flag and the NO_COLOR / TERM=dumb conventions.
func colorAllowed(noColorFlag bool, getenv func(string) string) bool {
	return !noColorFlag && getenv("NO_COLOR") == "" && getenv("TERM") != "dumb"
}

// colorEnabled reports whether output to stdout should be colored.
func colorEnabled(stdout io.Writer, noColorFlag bool, getenv func(string) string) bool {
	return colorAllowed(noColorFlag, getenv) && isTerminal(stdout)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
