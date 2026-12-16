package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/andy-trimble/mise/inventory"
)

func printResult(e *env, r inventory.Result) error {
	fmt.Fprintln(e.stdout, r.Entry.Description)
	for _, w := range r.Warnings {
		fmt.Fprintln(e.stderr, "warning: "+w)
	}
	return nil
}

func cmdMade(e *env, args []string) error {
	fs := newFlags("made")
	yield := fs.String("yield", "", "")
	pos, err := parse(fs, args, 1, "a product (beef, espagnole, demi or chicken)")
	if err != nil {
		return err
	}
	var y *float64
	if *yield != "" {
		n, err := parseAmount(*yield)
		if err != nil {
			return err
		}
		y = &n
	}
	r, err := e.svc.Made(e.ctx, pos[0], y)
	if err != nil {
		return err
	}
	return printResult(e, r)
}

func cmdCooked(e *env, args []string) error {
	pos, err := parse(newFlags("cooked"), args, 1, "a recipe name (quote it if it has spaces)")
	if err != nil {
		return err
	}
	r, err := e.svc.Cooked(e.ctx, pos[0])
	if err != nil {
		return err
	}
	return printResult(e, r)
}

func amountCmd(name string, fn func(e *env, item string, n float64) (inventory.Result, error)) command {
	return func(e *env, args []string) error {
		pos, err := parse(newFlags(name), args, 2, "an item and an amount")
		if err != nil {
			return err
		}
		n, err := parseAmount(pos[1])
		if err != nil {
			return err
		}
		r, err := fn(e, pos[0], n)
		if err != nil {
			return err
		}
		return printResult(e, r)
	}
}

var cmdSet = amountCmd("set", func(e *env, item string, n float64) (inventory.Result, error) {
	return e.svc.Set(e.ctx, item, n)
})

var cmdAdd = amountCmd("add", func(e *env, item string, n float64) (inventory.Result, error) {
	return e.svc.Add(e.ctx, item, n)
})

func cmdUndo(e *env, args []string) error {
	if _, err := parse(newFlags("undo"), args, 0, "no arguments"); err != nil {
		return err
	}
	entry, err := e.svc.Undo(e.ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.stdout, "undid: "+entry.Description)
	return nil
}

func cmdLog(e *env, args []string) error {
	fs := newFlags("log")
	n := fs.Int("n", 20, "")
	if _, err := parse(fs, args, 0, "no arguments besides -n"); err != nil {
		return err
	}
	if *n <= 0 {
		return usageErr("log -n must be more than 0")
	}
	entries, err := e.svc.Log(e.ctx, *n)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(e.stdout, "no changes yet")
		return nil
	}
	units, err := e.units()
	if err != nil {
		return err
	}
	for _, en := range entries {
		var ds []string
		for _, d := range en.Deltas {
			sign := "+"
			if d.Amount < 0 {
				sign = ""
			}
			ds = append(ds, sign+qtyText(d, units))
		}
		line := fmt.Sprintf("%s  %s  [%s]", en.At.In(time.Local).Format("2006-01-02 15:04"), en.Description, strings.Join(ds, ", "))
		if en.Undone {
			line += "  (undone)"
		}
		fmt.Fprintln(e.stdout, line)
	}
	return nil
}
