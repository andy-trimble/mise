package main

import (
	"fmt"

	"github.com/andy-trimble/mise/inventory"
)

func cmdMin(e *env, args []string) error {
	pos, err := parse(newFlags("min"), args, 2, "an item and an amount")
	if err != nil {
		return err
	}
	n, err := parseAmount(pos[1])
	if err != nil {
		return err
	}
	if err := e.svc.SetMin(e.ctx, pos[0], n); err != nil {
		return err
	}
	units, err := e.units()
	if err != nil {
		return err
	}
	name := inventory.ResolveName(pos[0])
	fmt.Fprintf(e.stdout, "%s minimum: %s\n", inventory.DisplayName(name), inventory.FormatAmount(n, units[name]))
	return nil
}

func cmdBatch(e *env, args []string) error {
	if len(args) == 0 {
		return usageErr("batch needs list, show or set")
	}
	switch args[0] {
	case "list":
		if _, err := parse(newFlags("batch list"), args[1:], 0, "no arguments"); err != nil {
			return err
		}
		return listBatches(e)
	case "show":
		pos, err := parse(newFlags("batch show"), args[1:], 1, "a product")
		if err != nil {
			return err
		}
		return showBatch(e, pos[0])
	case "set":
		fs := newFlags("batch set")
		yieldStr := fs.String("yield", "", "")
		var inputs inputsFlag
		fs.Var(&inputs, "input", "")
		pos, err := parse(fs, args[1:], 1, "a product")
		if err != nil {
			return err
		}
		if *yieldStr == "" {
			return usageErr("batch set needs --yield")
		}
		yield, err := parseAmount(*yieldStr)
		if err != nil {
			return err
		}
		if err := e.svc.SetBatchDef(e.ctx, inventory.BatchDef{Product: pos[0], Yield: yield, Inputs: inputs}); err != nil {
			return err
		}
		return showBatch(e, pos[0])
	}
	return usageErr("batch needs list, show or set, not %q", args[0])
}

func showBatch(e *env, product string) error {
	name := inventory.ResolveName(product)
	d, ok, err := e.svc.BatchDef(e.ctx, name)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintf(e.stdout, "no batch recipe set for %s\n", inventory.DisplayName(name))
		return nil
	}
	units, err := e.units()
	if err != nil {
		return err
	}
	fmt.Fprintln(e.stdout, batchLine(d, units))
	return nil
}

// listBatches prints every configured batch, in status-screen order.
func listBatches(e *env) error {
	st, err := e.svc.Status(e.ctx)
	if err != nil {
		return err
	}
	units := map[string]string{}
	for _, it := range st.Items {
		units[it.Name] = it.Unit
	}
	found := false
	for _, it := range st.Items {
		d, ok, err := e.svc.BatchDef(e.ctx, it.Name)
		if err != nil {
			return err
		}
		if ok {
			fmt.Fprintln(e.stdout, batchLine(d, units))
			found = true
		}
	}
	if !found {
		fmt.Fprintln(e.stdout, "no batches yet — set one with: mise batch set <product> --yield N --input ITEM=N ...")
	}
	return nil
}

// batchLine renders "beef stock batch: yields 16 cups, uses 2 onions, ...".
func batchLine(d inventory.BatchDef, units map[string]string) string {
	line := fmt.Sprintf("%s batch: yields %s", inventory.DisplayName(d.Product), inventory.FormatAmount(d.Yield, units[d.Product]))
	if len(d.Inputs) > 0 {
		line += ", uses " + qtyList(d.Inputs, units)
	}
	return line
}

func cmdRecipe(e *env, args []string) error {
	if len(args) == 0 {
		return usageErr("recipe needs add, list or remove")
	}
	switch args[0] {
	case "add":
		fs := newFlags("recipe add")
		stock := fs.String("stock", "", "")
		cupsStr := fs.String("cups", "2", "")
		demiStr := fs.String("demi", "1", "")
		pos, err := parse(fs, args[1:], 1, "a recipe name (quote it if it has spaces)")
		if err != nil {
			return err
		}
		if *stock == "" {
			return usageErr("recipe add needs --stock beef or --stock chicken")
		}
		cups, err := parseAmount(*cupsStr)
		if err != nil {
			return err
		}
		demi, err := parseAmount(*demiStr)
		if err != nil {
			return err
		}
		r, err := e.svc.AddRecipe(e.ctx, pos[0], *stock, cups, demi)
		if err != nil {
			return err
		}
		units, err := e.units()
		if err != nil {
			return err
		}
		fmt.Fprintf(e.stdout, "added %s: %s\n", r.Name, qtyList(r.Uses, units))
		return nil
	case "list":
		if _, err := parse(newFlags("recipe list"), args[1:], 0, "no arguments"); err != nil {
			return err
		}
		rs, err := e.svc.Recipes(e.ctx)
		if err != nil {
			return err
		}
		if len(rs) == 0 {
			fmt.Fprintln(e.stdout, "no recipes yet — add one with: mise recipe add <name> --stock beef|chicken")
			return nil
		}
		units, err := e.units()
		if err != nil {
			return err
		}
		for _, r := range rs {
			fmt.Fprintf(e.stdout, "%s: %s\n", r.Name, qtyList(r.Uses, units))
		}
		return nil
	case "remove":
		pos, err := parse(newFlags("recipe remove"), args[1:], 1, "a recipe name")
		if err != nil {
			return err
		}
		if err := e.svc.RemoveRecipe(e.ctx, pos[0]); err != nil {
			return err
		}
		fmt.Fprintf(e.stdout, "removed %s\n", inventory.ResolveName(pos[0]))
		return nil
	}
	return usageErr("recipe needs add, list or remove, not %q", args[0])
}
