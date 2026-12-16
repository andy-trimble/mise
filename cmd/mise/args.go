package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/andy-trimble/mise/inventory"
)

// parseInterspersed parses flags that may appear before, between or after
// positional arguments (stdlib flag stops at the first positional). Negative
// numbers such as -1 are positional unless they are a flag's value.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos, flags []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" || isNumber(a) {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue // fs.Parse reports it
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if err := fs.Parse(flags); err != nil {
		return nil, err
	}
	return pos, nil
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// inputsFlag is a repeatable --input item=amount flag.
type inputsFlag []inventory.Qty

func (f *inputsFlag) String() string { return "" }

func (f *inputsFlag) Set(v string) error {
	item, amt, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(item) == "" {
		return fmt.Errorf("want item=amount, got %q", v)
	}
	n, err := parseAmount(amt)
	if err != nil {
		return err
	}
	*f = append(*f, inventory.Qty{Item: item, Amount: n})
	return nil
}

func parseAmount(s string) (float64, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("not a number: %q", s)
	}
	return n, nil
}

// dbPath picks the database file: --db, then MISE_DB, then the default.
func dbPath(flagVal string, getenv func(string) string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	if v := getenv("MISE_DB"); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("can't find home directory; set MISE_DB or pass --db")
	}
	return filepath.Join(home, ".local", "share", "mise", "mise.db"), nil
}
