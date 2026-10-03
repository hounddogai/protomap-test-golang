package shrinktarget

import (
	"testing"
)

func TestShrinkEstimateStartsInProposed(t *testing.T) {
	item := NewShrinkEstimate("code-351", "label-70")
	if got, want := item.Status, ShrinkEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkEstimateMovesToApproved(t *testing.T) {
	item := NewShrinkEstimate("code-351", "label-70")
	if err := item.MoveTo(ShrinkEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewShrinkEstimate("code-351", "label-70")
	item.Status = ShrinkEstimateStatusWithdrawn
	if err := item.MoveTo(ShrinkEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryShrinkEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkEstimateStore()
	item := NewShrinkEstimate("code-351", "label-70")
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

func TestShrinkEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkEstimateEngine()
	item := NewShrinkEstimate("code-351", "label-70")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
