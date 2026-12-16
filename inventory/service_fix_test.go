package inventory_test

import (
	"errors"
	"math"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

func TestService_RejectsNonFinite(t *testing.T) {
	s := setup(t)
	for _, v := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		errs := map[string]error{}
		_, errs["set"] = s.Set(ctx, "onion", v)
		_, errs["add"] = s.Add(ctx, "onion", v)
		errs["min"] = s.SetMin(ctx, "beef", v)
		errs["yield"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: v, Inputs: mirepoix(2)})
		errs["input"] = s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef-stock", Yield: 16, Inputs: mirepoix(v)})
		_, errs["made"] = s.Made(ctx, "beef", ptr(v))
		_, errs["cups"] = s.AddRecipe(ctx, "soup", "beef", v, 1)
		_, errs["demi"] = s.AddRecipe(ctx, "soup", "beef", 2, v)
		for name, err := range errs {
			if !errors.Is(err, inventory.ErrInvalid) {
				t.Errorf("%v %s: err = %v, want ErrInvalid", v, name, err)
			}
		}
	}
}

func TestService_RejectsDuplicateInputs(t *testing.T) {
	s := newSvc(t)
	err := s.SetBatchDef(ctx, inventory.BatchDef{Product: "beef", Yield: 16,
		Inputs: []inventory.Qty{{Item: "onion", Amount: 1}, {Item: "onions", Amount: 1}}})
	if !errors.Is(err, inventory.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}
