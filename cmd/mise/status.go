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
	p := e.paint
	b.WriteString(p.bold(summaryLine(st)) + "\n\n")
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
			v := stepView(st.Steps, i, st.Items)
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

// numberList renders step numbers in order: "1", "1 and 2", "1, 2 and 3".
func numberList(nums []int) string {
	sort.Ints(nums)
	strs := make([]string, len(nums))
	for i, n := range nums {
		strs[i] = fmt.Sprint(n)
	}
	return joinAnd(strs)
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

// stepParts is one make-next step, split for the checklist layout.
type stepParts struct{ Mark, State, Detail string }

// stepView renders steps[i] as a mark (✓ ! ✗ ?), a short state and a detail line.
func stepView(steps []inventory.Step, i int, items []inventory.Item) stepParts {
	s := steps[i]
	units := map[string]string{}
	mins := map[string]*float64{}
	kinds := map[string]inventory.Kind{}
	for _, it := range items {
		units[it.Name], mins[it.Name], kinds[it.Name] = it.Unit, it.Min, it.Kind
	}
	need := func(qs []inventory.Qty) string {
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
	// earlier returns the number of the earlier step that makes product, or 0.
	earlier := func(product string) int {
		for j := 0; j < i; j++ {
			if steps[j].Product == product {
				return j + 1
			}
		}
		return 0
	}
	uses := "uses " + qtyList(s.Uses, units)
	switch s.State {
	case inventory.StepReady:
		state := "ready"
		var nums []int
		for _, a := range s.After {
			if n := earlier(a); n > 0 {
				nums = append(nums, n)
			}
		}
		if len(nums) > 0 {
			state = "ready after " + numberList(nums)
		}
		return stepParts{"✓", state, uses}
	case inventory.StepReadyBelowMin:
		var names, leaves []string
		for _, l := range s.Leaves {
			min := 0.0
			if mins[l.Item] != nil {
				min = *mins[l.Item]
			}
			names = append(names, inventory.DisplayName(l.Item))
			amt := inventory.FormatAmount(l.Amount, units[l.Item])
			if len(s.Leaves) > 1 {
				amt += " " + inventory.DisplayName(l.Item)
			}
			leaves = append(leaves, fmt.Sprintf("%s (min %s)", amt, inventory.FormatAmount(min, "")))
		}
		their := "its minimum"
		if len(names) > 1 {
			their = "their minimums"
		}
		return stepParts{"!", fmt.Sprintf("ready, but leaves %s below %s", joinAnd(names), their),
			uses + " · leaves " + strings.Join(leaves, ", ")}
	case inventory.StepShort:
		return stepParts{"✗", "short", need(s.Missing)}
	case inventory.StepBlocked:
		var nums []int
		var waits, uses, haves []string
		var other []inventory.Qty
		for _, m := range s.Missing {
			if kinds[m.Item] != inventory.KindProduct {
				other = append(other, m)
				continue
			}
			n := earlier(m.Item)
			if n > 0 {
				nums = append(nums, n)
				if steps[n-1].State != inventory.StepNoBatchDef {
					continue // the earlier step covers it
				}
			}
			total := 0.0
			for _, u := range s.Uses {
				if u.Item == m.Item {
					total = u.Amount
				}
			}
			if n == 0 {
				waits = append(waits, inventory.DisplayName(m.Item))
			}
			uses = append(uses, qtyText(inventory.Qty{Item: m.Item, Amount: total}, units))
			haves = append(haves, inventory.FormatAmount(total-m.Amount, units[m.Item]))
		}
		sort.Ints(nums)
		var on []string
		for _, n := range nums {
			on = append(on, fmt.Sprint(n))
		}
		on = append(on, waits...) // "waiting on 1 and beef stock"
		var detail []string
		if len(uses) > 0 {
			batch := "a batch uses"
			if s.Batches > 1 {
				batch = fmt.Sprintf("%d batches use", s.Batches)
			}
			if len(uses) == 1 { // "a batch uses 8 cups beef stock, you have 4 cups"
				detail = append(detail, fmt.Sprintf("%s %s, you have %s", batch, uses[0], haves[0]))
			} else { // "a batch uses 8 cups espagnole (you have 0 cups) and 8 cups beef stock (you have 6 cups)"
				parts := make([]string, len(uses))
				for k := range uses {
					parts[k] = fmt.Sprintf("%s (you have %s)", uses[k], haves[k])
				}
				detail = append(detail, fmt.Sprintf("%s %s", batch, joinAnd(parts)))
			}
		}
		if len(other) > 0 {
			detail = append(detail, "also "+need(other))
		}
		return stepParts{"✗", "waiting on " + joinAnd(on), strings.Join(detail, " · ")}
	case inventory.StepNoBatchDef:
		return stepParts{"?", "no batch recipe", fmt.Sprintf("run: mise batch set %s --yield N --input ITEM=N ...", s.Product)}
	}
	return stepParts{}
}

// summaryLine is the one-line answer at the top of status.
func summaryLine(st inventory.Status) string {
	if len(st.Steps) == 0 {
		return "Nothing to make — everything is at or above its minimum."
	}
	n := 0
	var noRecipe []string
	for _, s := range st.Steps {
		if s.State == inventory.StepNoBatchDef {
			noRecipe = append(noRecipe, inventory.DisplayName(s.Product))
			continue
		}
		n += s.Batches
	}
	tail := ""
	if len(noRecipe) == 1 {
		tail = " · " + noRecipe[0] + " needs a batch recipe"
	} else if len(noRecipe) > 1 {
		tail = " · " + joinAnd(noRecipe) + " need batch recipes"
	}
	if n == 0 {
		return "Can't plan yet" + tail
	}
	head := fmt.Sprintf("%d batches to make", n)
	if n == 1 {
		head = "1 batch to make"
	}
	units := map[string]string{}
	kinds := map[string]inventory.Kind{}
	for _, it := range st.Items {
		units[it.Name], kinds[it.Name] = it.Unit, it.Kind
	}
	var buy []string
	for _, p := range inventory.Shopping(st.Items, st.Steps) {
		if kinds[p.Item] == inventory.KindHerb {
			buy = append(buy, p.Item)
		} else {
			buy = append(buy, inventory.FormatQty(inventory.Qty{Item: p.Item, Amount: p.Buy}, units[p.Item]))
		}
	}
	if len(buy) == 0 {
		return head + " · nothing to buy" + tail
	}
	return head + " · buy " + strings.Join(buy, ", ") + tail
}
