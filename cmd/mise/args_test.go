package main

import (
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	for _, args := range [][]string{{"beef", "--yield", "12"}, {"--yield", "12", "beef"}} {
		fs := flag.NewFlagSet("made", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		y := fs.Float64("yield", 0, "")
		pos, err := parseInterspersed(fs, args)
		if err != nil || !reflect.DeepEqual(pos, []string{"beef"}) || *y != 12 {
			t.Errorf("%v: pos %v yield %v err %v", args, pos, *y, err)
		}
	}
	fs := flag.NewFlagSet("batch", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var in inputsFlag
	fs.Var(&in, "input", "")
	pos, err := parseInterspersed(fs, []string{"--input", "onion=2", "beef", "--input", "carrot=3"})
	if err != nil || !reflect.DeepEqual(pos, []string{"beef"}) || len(in) != 2 || in[0].Item != "onion" || in[1].Amount != 3 {
		t.Fatalf("pos %v inputs %+v err %v", pos, in, err)
	}
	fs = flag.NewFlagSet("x", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&in, "input", "")
	if _, err := parseInterspersed(fs, []string{"--input", "onion"}); err == nil {
		t.Fatal("want error for input without =")
	}
}

func TestParseInterspersed_NegativeNumbers(t *testing.T) {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	pos, err := parseInterspersed(fs, []string{"onion", "-1"})
	if err != nil || !reflect.DeepEqual(pos, []string{"onion", "-1"}) {
		t.Fatalf("pos %v err %v", pos, err)
	}
	fs = flag.NewFlagSet("made", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	y := fs.Float64("yield", 0, "")
	pos, err = parseInterspersed(fs, []string{"beef", "--yield", "-3"})
	if err != nil || !reflect.DeepEqual(pos, []string{"beef"}) || *y != -3 {
		t.Fatalf("flag value: pos %v yield %v err %v", pos, *y, err)
	}
	if _, err := parseInterspersed(fs, []string{"beef", "--bogus"}); err == nil {
		t.Fatal("want error for unknown flag")
	}
}

func TestDBPath(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "MISE_DB" {
				return v
			}
			return ""
		}
	}
	if p, _ := dbPath("/a.db", env("/b.db")); p != "/a.db" {
		t.Errorf("flag should win, got %s", p)
	}
	if p, _ := dbPath("", env("/b.db")); p != "/b.db" {
		t.Errorf("env should win, got %s", p)
	}
	if p, _ := dbPath("", env("")); !strings.HasSuffix(p, ".local/share/mise/mise.db") {
		t.Errorf("default, got %s", p)
	}
}
