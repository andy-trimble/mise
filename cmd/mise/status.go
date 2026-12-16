package main

import (
	"fmt"
	"sort"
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
	row(&b, "PRODUCT", "ON HAND", "MIN", "")
	for _, it := range products {
		itemRow(&b, it, true)
	}
	b.WriteString("\n")
	if vegHasMin {
		row(&b, "VEGETABLES", "ON HAND", "MIN", "")
	} else {
		row(&b, "VEGETABLES", "ON HAND", "", "")
	}
	for _, it := range veg {
		itemRow(&b, it, vegHasMin)
	}
	b.WriteString("\n")
	if len(herbs) > 0 {
		row(&b, "HERBS", "", "", "")
		for _, it := range herbs {
			state := "out"
			if it.OnHand >= 0.5 {
				state = "have"
			}
			row(&b, it.Name, state, "", "")
		}
		b.WriteString("\n")
	}
	if missingMin {
		b.WriteString("(— = no minimum set; set one with: mise min <product> <amount>)\n\n")
	}
	if len(st.Steps) == 0 {
		b.WriteString("Nothing to make — everything is at or above its minimum.\n")
	} else {
		b.WriteString("MAKE NEXT\n")
		for i := range st.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, stepLine(st.Steps, i, st.Items))
		}
	}
	_, err = fmt.Fprint(e.stdout, b.String())
	return err
}

func row(b *strings.Builder, name, onHand, min, flag string) {
	b.WriteString(strings.TrimRight(fmt.Sprintf("%-16s%-10s%-7s%s", name, onHand, min, flag), " ") + "\n")
}

func itemRow(b *strings.Builder, it inventory.Item, showMin bool) {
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
	row(b, inventory.DisplayName(it.Name), inventory.FormatAmount(it.OnHand, it.Unit), min, flag)
}

// stepNumbers renders "step 1", "steps 1 and 2" or "steps 1, 2 and 3".
func stepNumbers(nums []int) string {
	sort.Ints(nums)
	strs := make([]string, len(nums))
	for i, n := range nums {
		strs[i] = fmt.Sprint(n)
	}
	if len(strs) == 1 {
		return "step " + strs[0]
	}
	return "steps " + joinAnd(strs)
}

// joinAnd renders "a", "a and b" or "a, b and c".
func joinAnd(strs []string) string {
	if len(strs) <= 1 {
		return strings.Join(strs, "")
	}
	return strings.Join(strs[:len(strs)-1], ", ") + " and " + strs[len(strs)-1]
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// stepLine renders steps[i] (without its number).
func stepLine(steps []inventory.Step, i int, items []inventory.Item) string {
	s := steps[i]
	units := map[string]string{}
	mins := map[string]*float64{}
	kinds := map[string]inventory.Kind{}
	for _, it := range items {
		units[it.Name], mins[it.Name], kinds[it.Name] = it.Unit, it.Min, it.Kind
	}
	shortText := func(qs []inventory.Qty) string {
		var parts []string
		for _, m := range qs {
			if kinds[m.Item] == inventory.KindHerb {
				parts = append(parts, m.Item) // "thyme"
				continue
			}
			amt := inventory.FormatAmount(m.Amount, units[m.Item])
			name := strings.TrimPrefix(inventory.FormatQty(m, units[m.Item]), amt+" ")
			parts = append(parts, amt+" more "+name) // "2 more carrots"
		}
		return "need " + strings.Join(parts, ", ")
	}
	head := capitalize(inventory.DisplayName(s.Product))
	if s.Batches > 1 {
		head += fmt.Sprintf(" ×%d", s.Batches)
	}
	switch s.State {
	case inventory.StepReady:
		ready := "ready to make"
		if len(s.After) > 0 {
			var nums []int
			for _, a := range s.After {
				for j := 0; j < i; j++ {
					if steps[j].Product == a {
						nums = append(nums, j+1)
					}
				}
			}
			ready = "ready after " + stepNumbers(nums)
		}
		return fmt.Sprintf("%s — %s (uses %s)", head, ready, qtyList(s.Uses, units))
	case inventory.StepReadyBelowMin:
		var parts []string
		for _, l := range s.Leaves {
			min := 0.0
			if mins[l.Item] != nil {
				min = *mins[l.Item]
			}
			parts = append(parts, fmt.Sprintf("%s at %s, below the minimum of %s",
				inventory.DisplayName(l.Item), inventory.FormatAmount(l.Amount, units[l.Item]), inventory.FormatAmount(min, "")))
		}
		return fmt.Sprintf("%s — ready, but leaves %s", head, strings.Join(parts, "; "))
	case inventory.StepShort:
		return fmt.Sprintf("%s — short: %s", head, shortText(s.Missing))
	case inventory.StepBlocked:
		var names, uses, haves []string
		var veg []inventory.Qty
		for _, m := range s.Missing {
			if kinds[m.Item] != inventory.KindProduct {
				veg = append(veg, m)
				continue
			}
			need := 0.0
			for _, u := range s.Uses {
				if u.Item == m.Item {
					need = u.Amount
				}
			}
			names = append(names, inventory.DisplayName(m.Item))
			uses = append(uses, qtyText(inventory.Qty{Item: m.Item, Amount: need}, units))
			haves = append(haves, inventory.FormatAmount(need-m.Amount, units[m.Item]))
		}
		batch := "a batch uses"
		if s.Batches > 1 {
			batch = fmt.Sprintf("%d batches use", s.Batches)
		}
		var line string
		if len(names) == 1 { // "a batch uses 8 cups beef stock, you have 4 cups."
			line = fmt.Sprintf("make %s first: %s %s, you have %s.", names[0], batch, uses[0], haves[0])
		} else { // "a batch uses 8 cups espagnole (you have 0 cups) and 8 cups beef stock (you have 6 cups)."
			parts := make([]string, len(uses))
			for i := range uses {
				parts[i] = fmt.Sprintf("%s (you have %s)", uses[i], haves[i])
			}
			line = fmt.Sprintf("make %s first: %s %s.", joinAnd(names), batch, joinAnd(parts))
		}
		if len(veg) > 0 {
			line += " Also short: " + shortText(veg)
		}
		return fmt.Sprintf("%s — %s", head, line)
	case inventory.StepNoBatchDef:
		return fmt.Sprintf("%s — batch recipe not set — run: mise batch set %s --yield N --input onion=N ...", head, s.Product)
	}
	return head
}
