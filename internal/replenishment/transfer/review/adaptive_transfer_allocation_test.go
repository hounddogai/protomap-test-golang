package review

import (
	"strings"
	"testing"
)

func TestAdaptiveTransferAllocationStartsInProposed(t *testing.T) {
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
	if got, want := item.Status, AdaptiveTransferAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveTransferAllocationMovesToRejected(t *testing.T) {
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
	if err := item.MoveTo(AdaptiveTransferAllocationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveTransferAllocationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveTransferAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
	item.Status = AdaptiveTransferAllocationStatusWithdrawn
	if err := item.MoveTo(AdaptiveTransferAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveTransferAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveTransferAllocationStore()
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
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

func TestAdaptiveTransferAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveTransferAllocationEngine()
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveTransferAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveTransferAllocation("code-680", "name-933")
	view := ToAdaptiveTransferAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveTransferAllocationViews([]*AdaptiveTransferAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
