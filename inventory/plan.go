package inventory

import (
	"math"
	"sort"
)

// StepState says whether a recommended batch can be made now.
type StepState int

const (
	StepReady         StepState = iota // can be made
	StepReadyBelowMin                  // can be made, but leaves an input product below its minimum
	StepShort                          // missing ingredients (see Missing)
	StepBlocked                        // not enough of an input product (see Missing)
	StepNoBatchDef                     // below minimum but no batch definition set
)

// Step is one recommendation in the "make next" sequence.
type Step struct {
	Product string
	Batches int
	State   StepState
	Uses    []Qty    // total inputs for all Batches, in BatchDef.Inputs order
	Missing []Qty    // Short: ingredient shortfalls; Blocked: product-input shortfalls, then any ingredient shortfalls
	After   []string // products made by earlier steps this step relies on
	Leaves  []Qty    // ReadyBelowMin: input products and their amount after this step
}

const eps = 1e-9

func ceilBatches(amount, yield float64) int {
	if yield <= 0 || amount <= eps {
		return 0
	}
	return int(math.Ceil(amount/yield - eps))
}

// Plan returns the sequence of batches to make, carrying amounts forward from
// step to step so shared ingredients are not counted twice. It is pure.
func Plan(items []Item, defs map[string]BatchDef) []Step {
	onHand := map[string]float64{}
	min := map[string]float64{}
	kind := map[string]Kind{}
	seed := map[string]int{}
	var products, herbsOut []string
	for i, it := range items {
		if it.Kind == KindHerb && it.OnHand < 0.5 {
			herbsOut = append(herbsOut, it.Name)
		}
		onHand[it.Name] = it.OnHand
		kind[it.Name] = it.Kind
		seed[it.Name] = i
		if it.Min != nil {
			min[it.Name] = *it.Min
		}
		if it.Kind == KindProduct {
			products = append(products, it.Name)
		}
	}
	productInputs := func(p string) []Qty {
		var out []Qty
		for _, in := range defs[p].Inputs {
			if kind[in.Item] == KindProduct {
				out = append(out, in)
			}
		}
		return out
	}

	// 1. Batches each product needs for its own minimum.
	k := map[string]int{}
	noDef := map[string]bool{}
	frac := map[string]float64{}
	for _, it := range items {
		if it.Kind != KindProduct || it.Min == nil || it.OnHand >= *it.Min {
			continue
		}
		if *it.Min > 0 {
			frac[it.Name] = (*it.Min - it.OnHand) / *it.Min
		}
		d, ok := defs[it.Name]
		if !ok {
			noDef[it.Name] = true
			continue
		}
		k[it.Name] = ceilBatches(*it.Min-it.OnHand, d.Yield)
	}

	// 2. Propagate demand from consumers to their input products.
	inputsFirst := topoInputsFirst(products, productInputs)
	demand := map[string]float64{}
	for i := len(inputsFirst) - 1; i >= 0; i-- {
		q := inputsFirst[i]
		if k[q] == 0 {
			continue
		}
		for _, in := range productInputs(q) {
			demand[in.Item] += float64(k[q]) * in.Amount
			d, ok := defs[in.Item]
			if !ok {
				// Needed but no batch recipe: give it a step telling the user to set one.
				if min[in.Item]+demand[in.Item] > onHand[in.Item]+eps {
					noDef[in.Item] = true
				}
				continue
			}
			if need := ceilBatches(min[in.Item]+demand[in.Item]-onHand[in.Item], d.Yield); need > k[in.Item] {
				k[in.Item] = need
			}
		}
	}

	// 3. Order: inputs before consumers, then furthest below minimum, then seed order.
	inSet := func(p string) bool { return k[p] > 0 || noDef[p] }
	var pending []string
	for _, p := range products {
		if inSet(p) {
			pending = append(pending, p)
		}
	}
	emitted := map[string]bool{}
	var order []string
	for len(pending) > 0 {
		var ready []string
		for _, p := range pending {
			ok := true
			for _, in := range productInputs(p) {
				if inSet(in.Item) && !emitted[in.Item] {
					ok = false
				}
			}
			if ok {
				ready = append(ready, p)
			}
		}
		if len(ready) == 0 { // cycle: fall back to remaining order
			ready = pending
		}
		sort.SliceStable(ready, func(a, b int) bool {
			if frac[ready[a]] != frac[ready[b]] {
				return frac[ready[a]] > frac[ready[b]]
			}
			return seed[ready[a]] < seed[ready[b]]
		})
		next := ready[0]
		order = append(order, next)
		emitted[next] = true
		for i, p := range pending {
			if p == next {
				pending = append(pending[:i], pending[i+1:]...)
				break
			}
		}
	}

	// 4. Simulate in order.
	sim := map[string]float64{}
	for n, v := range onHand {
		sim[n] = v
	}
	produced := map[string]bool{}
	var steps []Step
	for _, p := range order {
		if noDef[p] {
			steps = append(steps, Step{Product: p, Batches: 1, State: StepNoBatchDef})
			continue
		}
		d := defs[p]
		kk := k[p]
		st := Step{Product: p, Batches: kk, State: StepReady}
		for _, in := range d.Inputs {
			st.Uses = append(st.Uses, Qty{in.Item, float64(kk) * in.Amount})
		}
		for _, u := range st.Uses {
			if kind[u.Item] != KindProduct {
				continue
			}
			if produced[u.Item] {
				st.After = append(st.After, u.Item)
			}
			if sim[u.Item] < u.Amount-eps {
				st.State = StepBlocked
				st.Missing = append(st.Missing, Qty{u.Item, u.Amount - sim[u.Item]})
			} else if left := sim[u.Item] - u.Amount; left < min[u.Item]-eps {
				st.Leaves = append(st.Leaves, Qty{u.Item, left})
			}
		}
		// Check vegetables even when blocked, so the user sees everything missing.
		for _, u := range st.Uses {
			if kind[u.Item] != KindProduct && sim[u.Item] < u.Amount-eps {
				if st.State == StepReady {
					st.State = StepShort
				}
				st.Missing = append(st.Missing, Qty{u.Item, u.Amount - sim[u.Item]})
			}
		}
		// Every batch needs every herb; herbs that are out come after vegetables.
		for _, h := range herbsOut {
			if st.State == StepReady {
				st.State = StepShort
			}
			st.Missing = append(st.Missing, Qty{h, 1})
		}
		if st.State == StepReady && len(st.Leaves) > 0 {
			st.State = StepReadyBelowMin
		}
		if st.State != StepReadyBelowMin {
			st.Leaves = nil
		}
		if st.State == StepReady || st.State == StepReadyBelowMin {
			sim[p] += float64(kk) * d.Yield
			for _, u := range st.Uses {
				sim[u.Item] -= u.Amount
			}
			produced[p] = true
		}
		steps = append(steps, st)
	}
	return steps
}

// topoInputsFirst orders products so each product's input products come first.
func topoInputsFirst(products []string, inputs func(string) []Qty) []string {
	var out []string
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var visit func(string)
	visit = func(p string) {
		if state[p] != 0 {
			return
		}
		state[p] = 1
		for _, in := range inputs(p) {
			visit(in.Item)
		}
		state[p] = 2
		out = append(out, p)
	}
	for _, p := range products {
		visit(p)
	}
	return out
}
