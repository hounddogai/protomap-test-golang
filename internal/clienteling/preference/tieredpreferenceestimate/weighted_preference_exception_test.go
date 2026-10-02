package tieredpreferenceestimate

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedPreferenceExceptionStartsInOpen(t *testing.T) {
	item := NewWeightedPreferenceException("code-394", "title-463")
	if got, want := item.Status, WeightedPreferenceExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPreferenceExceptionMovesToResolved(t *testing.T) {
	item := NewWeightedPreferenceException("code-394", "title-463")
	if err := item.MoveTo(WeightedPreferenceExceptionStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPreferenceExceptionStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPreferenceExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewWeightedPreferenceException("code-394", "title-463")
	item.Status = WeightedPreferenceExceptionStatusArchived
	if err := item.MoveTo(WeightedPreferenceExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedPreferenceExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPreferenceExceptionStore()
	item := NewWeightedPreferenceException("code-394", "title-463")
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

func TestWeightedPreferenceExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedPreferenceExceptionEngine(flags.NewRegistry())
	item := NewWeightedPreferenceException("code-394", "title-463")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
