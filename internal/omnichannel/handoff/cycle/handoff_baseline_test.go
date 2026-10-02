package cycle

import (
	"testing"
)

func TestHandoffBaselineStartsInDraft(t *testing.T) {
	item := NewHandoffBaseline("code-717", "name-136")
	if got, want := item.Status, HandoffBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffBaselineMovesToPending(t *testing.T) {
	item := NewHandoffBaseline("code-717", "name-136")
	if err := item.MoveTo(HandoffBaselineStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffBaselineStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoffBaseline("code-717", "name-136")
	item.Status = HandoffBaselineStatusClosed
	if err := item.MoveTo(HandoffBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryHandoffBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffBaselineStore()
	item := NewHandoffBaseline("code-717", "name-136")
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

func TestHandoffBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffBaselineEngine()
	item := NewHandoffBaseline("code-717", "name-136")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
