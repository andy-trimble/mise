package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andy-trimble/mise/inventory"
)

func cmdStatus(e *env, args []string) error {
	if _, err := parse(newFlags("status"), args, 0, "no arguments"); err != nil {
		return err
	}
	st, err := e.svc.Status(e.ctx)
	if err != nil {
		return err
	}
	var b strings.Builder
	p := e.paint
	b.WriteString(p.bold(inventory.Summary(st)) + "\n\n")
	var products, veg, herbs []inventory.Item
	vegHasMin, missingMin := false, false
	for _, it := range st.Items {
		switch it.Kind {
		case inventory.KindProduct:
			products = append(products, it)
			missingMin = missingMin || (it.Min == nil && !inventory.MinimumOptional(it.Name))
		case inventory.KindHerb:
			herbs = append(herbs, it)
		default:
			veg = append(veg, it)
			vegHasMin = vegHasMin || it.Min != nil
		}
	}
	header := func(name, onHand, min string) { b.WriteString(p.bold(rowStr(name, onHand, min, "")) + "\n") }
	header("PRODUCT", "ON HAND", "MIN")
	for _, it := range products {
		itemRow(&b, p, it, true)
	}
	b.WriteString("\n")
	if vegHasMin {
		header("VEGETABLES", "ON HAND", "MIN")
	} else {
		header("VEGETABLES", "ON HAND", "")
	}
	for _, it := range veg {
		itemRow(&b, p, it, vegHasMin)
	}
	b.WriteString("\n")
	if len(herbs) > 0 {
		header("HERBS", "", "")
		for _, it := range herbs {
			state, color := "out", p.red
			if it.OnHand >= 0.5 {
				state, color = "have", p.green
			}
			// The state is the last column, so coloring it can't disturb alignment.
			b.WriteString(strings.TrimSuffix(rowStr(it.Name, state, "", ""), state) + color(state) + "\n")
		}
		b.WriteString("\n")
	}
	if missingMin {
		b.WriteString("(— = no minimum set; set one with: mise min <product> <amount>)\n\n")
	}
	if len(st.Steps) > 0 {
		b.WriteString(p.bold("MAKE NEXT") + "\n")
		for i, s := range st.Steps {
			v := inventory.DescribeStep(st.Steps, i, st.Items)
			name := capitalize(inventory.DisplayName(s.Product))
			if s.Batches > 1 {
				name += fmt.Sprintf(" ×%d", s.Batches)
			}
			mark := map[string]func(string) string{"✓": p.green, "!": p.yellow, "✗": p.red}[v.Mark]
			if mark == nil {
				mark = func(s string) string { return s }
			}
			fmt.Fprintf(&b, "%d %s %-18s %s\n", i+1, mark(v.Mark), name, v.State)
			if v.Detail != "" {
				b.WriteString("    " + v.Detail + "\n")
			}
		}
	}
	out := strings.TrimRight(b.String(), "\n") + "\n"
	_, err = fmt.Fprint(e.stdout, out)
	return err
}

// rowStr lays out one table row; trailing spaces are trimmed.
func rowStr(name, onHand, min, flag string) string {
	return strings.TrimRight(fmt.Sprintf("%-16s%-10s%-7s%s", name, onHand, min, flag), " ")
}

// itemRow writes an item's row, coloring after layout so padding stays exact.
func itemRow(b *strings.Builder, p painter, it inventory.Item, showMin bool) {
	min, flag := "", ""
	if showMin {
		min = "—"
		if it.Min != nil {
			min = inventory.FormatAmount(*it.Min, "")
			if it.OnHand < *it.Min {
				flag = "▼ below minimum"
			}
		}
	}
	line := rowStr(inventory.DisplayName(it.Name), inventory.FormatAmount(it.OnHand, it.Unit), min, flag)
	if flag != "" {
		line = strings.TrimSuffix(line, flag) + p.red(flag)
	}
	if min == "—" {
		line = strings.Replace(line, "—", p.dim("—"), 1)
	}
	b.WriteString(line + "\n")
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
