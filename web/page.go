package web

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/andy-trimble/mise/inventory"
)

type pageData struct {
	CSS, Icon, TouchIcon string
	Flash                *flash
	Summary              string
	Steps                []stepCard
	Products             []itemRow
	Veg                  []itemRow
	Herbs                []itemRow
	Recipes              []recipeRow
	Buy                  []string
	NotCounted           []string
	Last                 *lastChange
}

type stepCard struct {
	Num                        int
	Name, Product, Mark, Tone  string
	State, Detail, Unit, Yield string
	CanMake                    bool
}

type itemRow struct {
	Name, Label, Value, Unit, Min string
	Below, Have                   bool
}

type recipeRow struct{ Name, Uses string }

type lastChange struct{ Desc, Ago string }

var tones = map[string]string{"✓": "ok", "!": "warn", "✗": "bad", "?": "muted"}

func (h *handler) pageData(ctx context.Context) (pageData, error) {
	st, err := h.svc.Status(ctx)
	if err != nil {
		return pageData{}, err
	}
	defs, err := h.svc.Store.BatchDefs(ctx)
	if err != nil {
		return pageData{}, err
	}
	recipes, err := h.svc.Recipes(ctx)
	if err != nil {
		return pageData{}, err
	}
	log, err := h.svc.Log(ctx, 50)
	if err != nil {
		return pageData{}, err
	}
	d := pageData{
		CSS:  "/static/style.css?v=" + cssVersion,
		Icon: "/static/favicon.svg?v=" + cssVersion,
		// iOS Home Screen bookmarks use only a PNG, never the SVG.
		TouchIcon: "/static/apple-touch-icon.png?v=" + cssVersion,
		// Keep each "·" on the line before it when the summary wraps.
		Summary: strings.ReplaceAll(inventory.Summary(st), " · ", "\u00a0· "),
	}
	units := map[string]string{}
	for _, it := range st.Items {
		units[it.Name] = it.Unit
	}
	qtys := func(qs []inventory.Qty) string {
		parts := make([]string, len(qs))
		for i, q := range qs {
			parts[i] = inventory.FormatQty(q, units[q.Item])
		}
		return strings.Join(parts, ", ")
	}

	for i, s := range st.Steps {
		t := inventory.DescribeStep(st.Steps, i, st.Items)
		c := stepCard{Num: i + 1, Name: capitalize(inventory.DisplayName(s.Product)), Product: s.Product,
			Mark: t.Mark, Tone: tones[t.Mark], State: t.State, Detail: t.Detail, Unit: units[s.Product],
			CanMake: s.State == inventory.StepReady || s.State == inventory.StepReadyBelowMin}
		if s.Batches > 1 {
			c.Name += fmt.Sprintf(" ×%d", s.Batches)
		}
		if def, ok := defs[s.Product]; ok {
			c.Yield = inventory.FormatAmount(def.Yield, "")
		}
		d.Steps = append(d.Steps, c)
	}

	for _, it := range st.Items {
		row := itemRow{Name: it.Name, Label: inventory.DisplayName(it.Name),
			Value: inventory.FormatAmount(it.OnHand, ""), Unit: it.Unit}
		if it.Min != nil {
			row.Min = "min " + inventory.FormatAmount(*it.Min, "")
			row.Below = it.OnHand < *it.Min
		}
		switch it.Kind {
		case inventory.KindProduct:
			d.Products = append(d.Products, row)
		case inventory.KindHerb:
			row.Have = it.OnHand >= 0.5
			d.Herbs = append(d.Herbs, row)
		default:
			d.Veg = append(d.Veg, row)
		}
	}

	for _, r := range recipes {
		d.Recipes = append(d.Recipes, recipeRow{Name: r.Name, Uses: qtys(r.Uses)})
	}

	for _, p := range inventory.Shopping(st.Items, st.Steps) {
		line := inventory.FormatQty(inventory.Qty{Item: p.Item, Amount: p.Buy}, units[p.Item])
		if p.Need != p.Buy {
			line += fmt.Sprintf(" (%s needed)", inventory.FormatAmount(p.Need, units[p.Item]))
		}
		d.Buy = append(d.Buy, line)
	}
	for _, s := range st.Steps {
		if s.State == inventory.StepNoBatchDef {
			d.NotCounted = append(d.NotCounted, inventory.DisplayName(s.Product))
		}
	}

	// Undo reverses the newest change that isn't already undone.
	for _, e := range log {
		if !e.Undone {
			d.Last = &lastChange{Desc: e.Description, Ago: ago(time.Since(e.At))}
			break
		}
	}
	return d, nil
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	default:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
