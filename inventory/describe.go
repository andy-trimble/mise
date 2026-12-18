package inventory

import (
	"fmt"
	"sort"
	"strings"
)

// This file holds the plain-English wording of the make-next plan, shared by
// every front end. It has no color and no layout.

func qtyList(qs []Qty, units map[string]string) string {
	parts := make([]string, len(qs))
	for i, q := range qs {
		parts[i] = FormatQty(q, units[q.Item])
	}
	return strings.Join(parts, ", ")
}

// numberList renders step numbers in order: "1", "1 and 2", "1, 2 and 3".
func numberList(nums []int) string {
	sort.Ints(nums)
	strs := make([]string, len(nums))
	for i, n := range nums {
		strs[i] = fmt.Sprint(n)
	}
	return JoinAnd(strs)
}

// JoinAnd renders "a", "a and b" or "a, b and c".
func JoinAnd(strs []string) string {
	if len(strs) <= 1 {
		return strings.Join(strs, "")
	}
	return strings.Join(strs[:len(strs)-1], ", ") + " and " + strs[len(strs)-1]
}

// StepText is one make-next step, split for the checklist layout.
type StepText struct{ Mark, State, Detail string }

// DescribeStep renders steps[i] as a mark (✓ ! ✗ ?), a short state and a detail line.
func DescribeStep(steps []Step, i int, items []Item) StepText {
	s := steps[i]
	units := map[string]string{}
	mins := map[string]*float64{}
	kinds := map[string]Kind{}
	for _, it := range items {
		units[it.Name], mins[it.Name], kinds[it.Name] = it.Unit, it.Min, it.Kind
	}
	need := func(qs []Qty) string {
		var parts []string
		for _, m := range qs {
			if kinds[m.Item] == KindHerb {
				parts = append(parts, m.Item) // "thyme"
				continue
			}
			amt := FormatAmount(m.Amount, units[m.Item])
			name := strings.TrimPrefix(FormatQty(m, units[m.Item]), amt+" ")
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
	case StepReady:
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
		return StepText{"✓", state, uses}
	case StepReadyBelowMin:
		var names, leaves []string
		for _, l := range s.Leaves {
			min := 0.0
			if mins[l.Item] != nil {
				min = *mins[l.Item]
			}
			names = append(names, DisplayName(l.Item))
			amt := FormatAmount(l.Amount, units[l.Item])
			if len(s.Leaves) > 1 {
				amt += " " + DisplayName(l.Item)
			}
			leaves = append(leaves, fmt.Sprintf("%s (min %s)", amt, FormatAmount(min, "")))
		}
		their := "its minimum"
		if len(names) > 1 {
			their = "their minimums"
		}
		return StepText{"!", fmt.Sprintf("ready, but leaves %s below %s", JoinAnd(names), their),
			uses + " · leaves " + strings.Join(leaves, ", ")}
	case StepShort:
		return StepText{"✗", "short", need(s.Missing)}
	case StepBlocked:
		var nums []int
		var waits, uses, haves []string
		var other []Qty
		for _, m := range s.Missing {
			if kinds[m.Item] != KindProduct {
				other = append(other, m)
				continue
			}
			n := earlier(m.Item)
			if n > 0 {
				nums = append(nums, n)
				if steps[n-1].State != StepNoBatchDef {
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
				waits = append(waits, DisplayName(m.Item))
			}
			uses = append(uses, FormatQty(Qty{Item: m.Item, Amount: total}, units[m.Item]))
			haves = append(haves, FormatAmount(total-m.Amount, units[m.Item]))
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
				detail = append(detail, fmt.Sprintf("%s %s", batch, JoinAnd(parts)))
			}
		}
		if len(other) > 0 {
			detail = append(detail, "also "+need(other))
		}
		return StepText{"✗", "waiting on " + JoinAnd(on), strings.Join(detail, " · ")}
	case StepNoBatchDef:
		return StepText{"?", "no batch recipe", fmt.Sprintf("run: mise batch set %s --yield N --input ITEM=N ...", s.Product)}
	}
	return StepText{}
}

// Summary is the one-line answer at the top of a status view.
func Summary(st Status) string {
	if len(st.Steps) == 0 {
		return "Nothing to make — everything is at or above its minimum."
	}
	n := 0
	var noRecipe []string
	for _, s := range st.Steps {
		if s.State == StepNoBatchDef {
			noRecipe = append(noRecipe, DisplayName(s.Product))
			continue
		}
		n += s.Batches
	}
	tail := ""
	if len(noRecipe) == 1 {
		tail = " · " + noRecipe[0] + " needs a batch recipe"
	} else if len(noRecipe) > 1 {
		tail = " · " + JoinAnd(noRecipe) + " need batch recipes"
	}
	if n == 0 {
		return "Can't plan yet" + tail
	}
	head := fmt.Sprintf("%d batches to make", n)
	if n == 1 {
		head = "1 batch to make"
	}
	units := map[string]string{}
	kinds := map[string]Kind{}
	for _, it := range st.Items {
		units[it.Name], kinds[it.Name] = it.Unit, it.Kind
	}
	var buy []string
	for _, p := range Shopping(st.Items, st.Steps) {
		if kinds[p.Item] == KindHerb {
			buy = append(buy, p.Item)
		} else {
			buy = append(buy, FormatQty(Qty{Item: p.Item, Amount: p.Buy}, units[p.Item]))
		}
	}
	if len(buy) == 0 {
		return head + " · nothing to buy" + tail
	}
	return head + " · buy " + strings.Join(buy, ", ") + tail
}
