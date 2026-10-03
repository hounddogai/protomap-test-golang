package profile

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeCycleStartsInCreated(t *testing.T) {
	item := NewFeeCycle("code-225", "label-694")
	if got, want := item.Status, FeeCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeCycleMovesToPublished(t *testing.T) {
	item := NewFeeCycle("code-225", "label-694")
	if err := item.MoveTo(FeeCycleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeCycleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewFeeCycle("code-225", "label-694")
	item.Status = FeeCycleStatusRetired
	if err := item.MoveTo(FeeCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFeeCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeCycleStore()
	item := NewFeeCycle("code-225", "label-694")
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

func TestFeeCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeCycleEngine(flags.NewRegistry())
	item := NewFeeCycle("code-225", "label-694")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
