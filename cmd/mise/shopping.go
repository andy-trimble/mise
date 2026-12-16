package main

import (
	"fmt"

	"github.com/andy-trimble/mise/inventory"
)

func cmdShopping(e *env, args []string) error {
	if _, err := parse(newFlags("shopping"), args, 0, "no arguments"); err != nil {
		return err
	}
	st, err := e.svc.Status(e.ctx)
	if err != nil {
		return err
	}
	units := map[string]string{}
	for _, it := range st.Items {
		units[it.Name] = it.Unit
	}
	list := inventory.Shopping(st.Items, st.Steps)
	if len(list) == 0 {
		fmt.Fprintln(e.stdout, "Nothing to buy — you have the vegetables and herbs for everything on the make-next list.")
	} else {
		fmt.Fprintln(e.stdout, "To make everything on the make-next list, buy:")
		for _, p := range list {
			line := "  " + inventory.FormatQty(inventory.Qty{Item: p.Item, Amount: p.Buy}, units[p.Item])
			if p.Need != p.Buy {
				line += fmt.Sprintf(" (%s needed)", inventory.FormatAmount(p.Need, units[p.Item]))
			}
			fmt.Fprintln(e.stdout, line)
		}
	}
	for _, s := range st.Steps {
		if s.State == inventory.StepNoBatchDef {
			fmt.Fprintf(e.stdout, "Not counted: %s (batch recipe not set).\n", inventory.DisplayName(s.Product))
		}
	}
	return nil
}
