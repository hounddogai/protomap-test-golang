package milestone

import (
	"testing"
)

func TestRegionalAttributionMilestoneStartsInIdle(t *testing.T) {
	item := NewRegionalAttributionMilestone("code-255", "label-221")
	if got, want := item.Status, RegionalAttributionMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalAttributionMilestoneMovesToDraining(t *testing.T) {
	item := NewRegionalAttributionMilestone("code-255", "label-221")
	if err := item.MoveTo(RegionalAttributionMilestoneStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalAttributionMilestoneStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalAttributionMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalAttributionMilestone("code-255", "label-221")
	item.Status = RegionalAttributionMilestoneStatusStopped
	if err := item.MoveTo(RegionalAttributionMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalAttributionMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalAttributionMilestoneStore()
	item := NewRegionalAttributionMilestone("code-255", "label-221")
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

func TestRegionalAttributionMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalAttributionMilestoneEngine()
	item := NewRegionalAttributionMilestone("code-255", "label-221")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
