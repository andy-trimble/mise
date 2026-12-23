package inventory

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Service is the entry point for every front end (CLI now, web later).
type Service struct{ Store Store }

// Result is what an inventory change returns: the log entry written and any
// warnings (e.g. an item went below zero).
type Result struct {
	Entry     LogEntry
	Warnings  []string
	BelowZero []Qty // changed items now below zero, with the amount on hand
}

// Status is everything on hand plus the recommended batch sequence.
type Status struct {
	Items []Item
	Steps []Step
}

// FormatAmount renders an amount with its unit, e.g. "16 cups", "1.5 tbsp", "3".
func FormatAmount(v float64, unit string) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if unit == "" {
		return s
	}
	if v == 1 || v == -1 {
		if one, ok := singular[unit]; ok {
			unit = one
		}
	}
	return s + " " + unit
}

// singular maps plural unit names to their form for exactly one.
var singular = map[string]string{"cups": "cup"}

// plural maps counted item names to their plural; names not listed (celery)
// read the same either way.
var plural = map[string]string{"onion": "onions", "carrot": "carrots"}

// FormatQty renders an amount of an item, e.g. "8 cups beef stock",
// "2 onions", "1 carrot", "3 celery".
func FormatQty(q Qty, unit string) string {
	name := DisplayName(q.Item)
	if unit == "" && q.Amount != 1 && q.Amount != -1 {
		if p, ok := plural[q.Item]; ok {
			name = p
		}
	}
	return FormatAmount(q.Amount, unit) + " " + name
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func finite(vs ...float64) error {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return invalid("not a usable number: %v", v)
		}
	}
	return nil
}

func notFound(what, name string) error {
	return fmt.Errorf("%w: unknown %s %q", ErrNotFound, what, name)
}

func (s *Service) items(ctx context.Context) (map[string]Item, []Item, error) {
	list, err := s.Store.Items(ctx)
	if err != nil {
		return nil, nil, err
	}
	m := map[string]Item{}
	for _, it := range list {
		m[it.Name] = it
	}
	return m, list, nil
}

func (s *Service) item(ctx context.Context, name string) (Item, error) {
	m, _, err := s.items(ctx)
	if err != nil {
		return Item{}, err
	}
	it, ok := m[name]
	if !ok {
		return Item{}, notFound("item", name)
	}
	return it, nil
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	_, list, err := s.items(ctx)
	if err != nil {
		return Status{}, err
	}
	defs, err := s.Store.BatchDefs(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{Items: list, Steps: Plan(list, defs)}, nil
}

// apply writes deltas and collects warnings for touched items now below zero.
// Once they're written the change is a success: a caller leaving doesn't stop
// the check that follows, and a failed check is only a warning, since an error
// would invite making the same change again.
func (s *Service) apply(ctx context.Context, kind EntryKind, desc string, deltas []Qty) (Result, error) {
	e, err := s.Store.Apply(ctx, kind, desc, deltas)
	if err != nil {
		return Result{}, err
	}
	r := Result{Entry: e}
	m, _, err := s.items(context.WithoutCancel(ctx))
	if err != nil {
		r.Warnings = append(r.Warnings, fmt.Sprintf("saved, but couldn't check what's left: %v", err))
		return r, nil
	}
	seen := map[string]bool{}
	for _, d := range deltas {
		it := m[d.Item]
		if seen[d.Item] || it.OnHand >= 0 {
			continue
		}
		seen[d.Item] = true
		r.BelowZero = append(r.BelowZero, Qty{it.Name, it.OnHand})
		r.Warnings = append(r.Warnings, fmt.Sprintf("%s is now %s — fix with: mise set %s <amount>",
			DisplayName(it.Name), FormatAmount(it.OnHand, it.Unit), it.Name))
	}
	return r, nil
}

// Made records a batch of product. yield overrides the batch's usual yield;
// the inputs deducted are always the batch definition's.
func (s *Service) Made(ctx context.Context, product string, yield *float64) (Result, error) {
	product = ResolveName(product)
	m, list, err := s.items(ctx)
	if err != nil {
		return Result{}, err
	}
	it, ok := m[product]
	if !ok {
		return Result{}, notFound("item", product)
	}
	if it.Kind != KindProduct {
		return Result{}, invalid("%s is not something you make", DisplayName(product))
	}
	d, ok, err := s.BatchDef(ctx, product)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, invalid("no batch recipe set for %s — run: mise batch set %s --yield N --input onion=N ...", DisplayName(product), product)
	}
	y := d.Yield
	if yield != nil {
		if err := finite(*yield); err != nil {
			return Result{}, err
		}
		if *yield <= 0 {
			return Result{}, invalid("yield must be more than 0")
		}
		y = *yield
	}
	deltas := []Qty{{product, y}}
	for _, in := range d.Inputs {
		deltas = append(deltas, Qty{in.Item, -in.Amount})
	}
	r, err := s.apply(ctx, EntryBatch, fmt.Sprintf("made %s (%s)", DisplayName(product), FormatAmount(y, it.Unit)), deltas)
	if err != nil {
		return r, err
	}
	for _, h := range list { // a batch doesn't change the herbs, so the earlier read will do
		if h.Kind == KindHerb && h.OnHand < 0.5 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("you're marked out of %s — if you have some, run: mise have %s", h.Name, h.Name))
		}
	}
	return r, nil
}

func herbErr(name string) error {
	return invalid("%s is tracked as have or out — use: mise have %s or mise out %s", name, name, name)
}

// Have marks an herb as on hand.
func (s *Service) Have(ctx context.Context, herb string) (Result, error) {
	return s.setHerb(ctx, herb, true)
}

// Out marks an herb as used up.
func (s *Service) Out(ctx context.Context, herb string) (Result, error) {
	return s.setHerb(ctx, herb, false)
}

func (s *Service) setHerb(ctx context.Context, herb string, have bool) (Result, error) {
	herb = ResolveName(herb)
	it, err := s.item(ctx, herb)
	if err != nil {
		return Result{}, err
	}
	if it.Kind != KindHerb {
		return Result{}, invalid("%s isn't an herb — use: mise set %s <amount>", DisplayName(herb), herb)
	}
	amount, desc := 0.0, "out of "+herb
	if have {
		amount, desc = 1, "have "+herb
	}
	if (it.OnHand >= 0.5) == have {
		return Result{Entry: LogEntry{Description: "already " + desc}}, nil
	}
	e, err := s.Store.SetTo(ctx, herb, amount, desc)
	if err != nil {
		return Result{}, err
	}
	return Result{Entry: e}, nil
}

func normRecipe(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func (s *Service) Cooked(ctx context.Context, recipe string) (Result, error) {
	recipe = normRecipe(recipe)
	rs, err := s.Store.Recipes(ctx)
	if err != nil {
		return Result{}, err
	}
	for _, r := range rs {
		if r.Name == recipe {
			deltas := make([]Qty, 0, len(r.Uses))
			for _, u := range r.Uses {
				deltas = append(deltas, Qty{u.Item, -u.Amount})
			}
			return s.apply(ctx, EntryCook, "cooked "+r.Name, deltas)
		}
	}
	return Result{}, notFound("recipe", recipe)
}

// Set records a counted amount; the log stores the difference so undo works.
func (s *Service) Set(ctx context.Context, name string, amount float64) (Result, error) {
	name = ResolveName(name)
	if err := finite(amount); err != nil {
		return Result{}, err
	}
	if amount < 0 {
		return Result{}, invalid("amount can't be negative")
	}
	it, err := s.item(ctx, name)
	if err != nil {
		return Result{}, err
	}
	if it.Kind == KindHerb {
		return Result{}, herbErr(name)
	}
	e, err := s.Store.SetTo(ctx, name, amount, fmt.Sprintf("set %s to %s", DisplayName(name), FormatAmount(amount, it.Unit)))
	if err != nil {
		return Result{}, err
	}
	return Result{Entry: e}, nil
}

// Add adds to an amount; a negative amount means some was used.
func (s *Service) Add(ctx context.Context, name string, amount float64) (Result, error) {
	name = ResolveName(name)
	if err := finite(amount); err != nil {
		return Result{}, err
	}
	it, err := s.item(ctx, name)
	if err != nil {
		return Result{}, err
	}
	if it.Kind == KindHerb {
		return Result{}, herbErr(name)
	}
	verb, n := "added", amount
	if amount < 0 {
		verb, n = "used", -amount
	}
	return s.apply(ctx, EntryAdjust, fmt.Sprintf("%s %s", verb, FormatQty(Qty{name, n}, it.Unit)),
		[]Qty{{name, amount}})
}

func (s *Service) Undo(ctx context.Context) (LogEntry, error) { return s.Store.UndoLast(ctx) }

func (s *Service) Log(ctx context.Context, n int) ([]LogEntry, error) { return s.Store.Log(ctx, n) }

// SetMin sets the minimum for a product or ingredient.
func (s *Service) SetMin(ctx context.Context, name string, min float64) error {
	name = ResolveName(name)
	if err := finite(min); err != nil {
		return err
	}
	if min < 0 {
		return invalid("minimum can't be negative")
	}
	it, err := s.item(ctx, name)
	if err != nil {
		return err
	}
	if it.Kind == KindHerb {
		return herbErr(name)
	}
	return s.Store.SetMin(ctx, name, &min)
}

func (s *Service) BatchDef(ctx context.Context, product string) (BatchDef, bool, error) {
	defs, err := s.Store.BatchDefs(ctx)
	if err != nil {
		return BatchDef{}, false, err
	}
	d, ok := defs[ResolveName(product)]
	return d, ok, nil
}

func (s *Service) SetBatchDef(ctx context.Context, d BatchDef) error {
	d.Product = ResolveName(d.Product)
	m, _, err := s.items(ctx)
	if err != nil {
		return err
	}
	it, ok := m[d.Product]
	if !ok {
		return notFound("item", d.Product)
	}
	if it.Kind != KindProduct {
		return invalid("%s is not something you make", DisplayName(d.Product))
	}
	if err := finite(d.Yield); err != nil {
		return err
	}
	if d.Yield <= 0 {
		return invalid("yield must be more than 0")
	}
	inputs := make([]Qty, 0, len(d.Inputs))
	seen := map[string]bool{}
	for _, in := range d.Inputs {
		in.Item = ResolveName(in.Item)
		if m[in.Item].Kind == KindHerb {
			return invalid("every batch uses parsley and thyme automatically; don't list %s", in.Item)
		}
		if seen[in.Item] {
			return invalid("%s is listed more than once", in.Item)
		}
		seen[in.Item] = true
		if err := finite(in.Amount); err != nil {
			return err
		}
		if _, ok := m[in.Item]; !ok {
			return invalid("unknown item %q", in.Item)
		}
		if in.Item == d.Product {
			return invalid("%s can't be an input to itself", DisplayName(in.Item))
		}
		if in.Amount <= 0 {
			return invalid("amount of %s must be more than 0", in.Item)
		}
		inputs = append(inputs, in)
	}
	d.Inputs = inputs
	return s.Store.SetBatchDef(ctx, d)
}

// AddRecipe adds or replaces a recipe using cups of stock ("beef" or
// "chicken") and tablespoons of demi.
func (s *Service) AddRecipe(ctx context.Context, name, stock string, cups, demi float64) (Recipe, error) {
	name = normRecipe(name)
	if name == "" {
		return Recipe{}, invalid("recipe name is empty")
	}
	st := ResolveName(stock)
	if st != "beef-stock" && st != "chicken-stock" {
		return Recipe{}, invalid("stock must be beef or chicken, not %q", stock)
	}
	if err := finite(cups, demi); err != nil {
		return Recipe{}, err
	}
	if cups < 0 || demi < 0 {
		return Recipe{}, invalid("amounts can't be negative")
	}
	r := Recipe{Name: name}
	if cups > 0 {
		r.Uses = append(r.Uses, Qty{st, cups})
	}
	if demi > 0 {
		r.Uses = append(r.Uses, Qty{"demi", demi})
	}
	return r, s.Store.PutRecipe(ctx, r)
}

func (s *Service) Recipes(ctx context.Context) ([]Recipe, error) { return s.Store.Recipes(ctx) }

func (s *Service) RemoveRecipe(ctx context.Context, name string) error {
	return s.Store.DeleteRecipe(ctx, normRecipe(name))
}
