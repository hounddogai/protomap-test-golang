package allocation

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderAllocationStartsInDraft(t *testing.T) {
	item := NewPriceLadderAllocation("code-191", "name-300")
	if got, want := item.Status, PriceLadderAllocationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderAllocationMovesToPending(t *testing.T) {
	item := NewPriceLadderAllocation("code-191", "name-300")
	if err := item.MoveTo(PriceLadderAllocationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderAllocationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderAllocationRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceLadderAllocation("code-191", "name-300")
	item.Status = PriceLadderAllocationStatusClosed
	if err := item.MoveTo(PriceLadderAllocationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPriceLadderAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderAllocationStore()
	item := NewPriceLadderAllocation("code-191", "name-300")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestPriceLadderAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderAllocationEngine(flags.NewRegistry())
	item := NewPriceLadderAllocation("code-191", "name-300")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
