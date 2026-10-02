package estimate

import (
	"testing"
)

func TestRegionalUpliftVarianceStartsInProposed(t *testing.T) {
	item := NewRegionalUpliftVariance("code-614", "name-977")
	if got, want := item.Status, RegionalUpliftVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalUpliftVarianceMovesToApproved(t *testing.T) {
	item := NewRegionalUpliftVariance("code-614", "name-977")
	if err := item.MoveTo(RegionalUpliftVarianceStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalUpliftVarianceStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalUpliftVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRegionalUpliftVariance("code-614", "name-977")
	item.Status = RegionalUpliftVarianceStatusWithdrawn
	if err := item.MoveTo(RegionalUpliftVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalUpliftVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalUpliftVarianceStore()
	item := NewRegionalUpliftVariance("code-614", "name-977")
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

func TestRegionalUpliftVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalUpliftVarianceEngine()
	item := NewRegionalUpliftVariance("code-614", "name-977")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
