package inventory

import "math"

// Purchase is one line of a shopping list. Need is the exact shortfall;
// Buy rounds counted items (unit "") up to whole ones.
type Purchase struct {
	Item string
	Need float64
	Buy  float64
}

// Shopping returns the ingredients to buy so that every step in steps can be
// made and each ingredient still ends at or above its minimum, if it has one.
// Steps with no batch definition can't be counted and are skipped; callers
// should say so. Unlike a step's Missing, this totals across all steps.
func Shopping(items []Item, steps []Step) []Purchase {
	total := map[string]float64{}
	for _, s := range steps {
		if s.State == StepNoBatchDef {
			continue
		}
		for _, u := range s.Uses {
			total[u.Item] += u.Amount
		}
	}
	var out []Purchase
	for _, it := range items {
		if it.Kind != KindIngredient {
			continue
		}
		need := total[it.Name] - it.OnHand
		if it.Min != nil {
			need += *it.Min
		}
		if need <= eps {
			continue
		}
		buy := need
		if it.Unit == "" {
			buy = math.Ceil(need - eps)
		}
		out = append(out, Purchase{Item: it.Name, Need: need, Buy: buy})
	}
	counted := false
	for _, s := range steps {
		counted = counted || s.State != StepNoBatchDef
	}
	for _, it := range items {
		if counted && it.Kind == KindHerb && it.OnHand < 0.5 {
			out = append(out, Purchase{Item: it.Name, Need: 1, Buy: 1})
		}
	}
	return out
}
