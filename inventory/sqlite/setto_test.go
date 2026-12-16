package sqlite

import (
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

// SetTo computes the change inside its own transaction, so the log records the real difference.
func TestStore_SetTo(t *testing.T) {
	s := open(t)
	s.Apply(ctx, inventory.EntryAdjust, "add", []inventory.Qty{{Item: "onion", Amount: 5}})
	e, err := s.SetTo(ctx, "onion", 2, "set onion to 2")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Deltas) != 1 || e.Deltas[0].Amount != -3 || onHand(t, s)["onion"] != 2 {
		t.Fatalf("entry %+v onion %v", e, onHand(t, s)["onion"])
	}
	if _, err := s.SetTo(ctx, "leek", 1, "x"); err == nil {
		t.Fatal("want error for unknown item")
	}
}
