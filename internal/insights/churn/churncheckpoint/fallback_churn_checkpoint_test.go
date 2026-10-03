package churncheckpoint

import (
	"strings"
	"testing"
)

func TestFallbackChurnCheckpointStartsInDraft(t *testing.T) {
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
	if got, want := item.Status, FallbackChurnCheckpointStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackChurnCheckpointMovesToActive(t *testing.T) {
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
	if err := item.MoveTo(FallbackChurnCheckpointStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackChurnCheckpointStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackChurnCheckpointRejectsMovesFromClosed(t *testing.T) {
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
	item.Status = FallbackChurnCheckpointStatusClosed
	if err := item.MoveTo(FallbackChurnCheckpointStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFallbackChurnCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackChurnCheckpointStore()
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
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

func TestFallbackChurnCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackChurnCheckpointEngine()
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackChurnCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackChurnCheckpoint("code-647", "label-368")
	view := ToFallbackChurnCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackChurnCheckpointViews([]*FallbackChurnCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
