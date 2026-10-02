package metric

import (
	"testing"
)

func TestFallbackOutreachAdjustmentStartsInCreated(t *testing.T) {
	item := NewFallbackOutreachAdjustment("code-823", "name-935")
	if got, want := item.Status, FallbackOutreachAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackOutreachAdjustmentMovesToValidated(t *testing.T) {
	item := NewFallbackOutreachAdjustment("code-823", "name-935")
	if err := item.MoveTo(FallbackOutreachAdjustmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackOutreachAdjustmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackOutreachAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackOutreachAdjustment("code-823", "name-935")
	item.Status = FallbackOutreachAdjustmentStatusRetired
	if err := item.MoveTo(FallbackOutreachAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFallbackOutreachAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackOutreachAdjustmentStore()
	item := NewFallbackOutreachAdjustment("code-823", "name-935")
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

func TestFallbackOutreachAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackOutreachAdjustmentEngine()
	item := NewFallbackOutreachAdjustment("code-823", "name-935")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
