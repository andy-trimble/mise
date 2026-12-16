package sqlite

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/andy-trimble/mise/inventory"
)

// Several processes opening a brand-new database at once must all succeed.
func TestStore_ConcurrentFirstOpen(t *testing.T) {
	for trial := 0; trial < 15; trial++ {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("m%d.db", trial))
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s, err := Open(path)
				if err != nil {
					errs <- err
					return
				}
				s.Close()
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("trial %d: %v", trial, err)
		}
	}
}

// Separate connections writing and undoing at once must not fail with "database is locked".
func TestStore_ConcurrentWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	s0, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s0.Close()
	var wg sync.WaitGroup
	errs := make(chan error, 80)
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s, err := Open(path)
			if err != nil {
				errs <- err
				return
			}
			defer s.Close()
			if _, err := s.Apply(ctx, inventory.EntryAdjust, "add", []inventory.Qty{{Item: "onion", Amount: 1}}); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			s, err := Open(path)
			if err != nil {
				errs <- err
				return
			}
			defer s.Close()
			if _, err := s.UndoLast(ctx); err != nil && err != inventory.ErrNothingToUndo {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
