package exception

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkVarianceStartsInNew(t *testing.T) {
	item := NewShrinkVariance("code-84", "name-338")
	if got, want := item.Status, ShrinkVarianceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkVarianceMovesToDone(t *testing.T) {
	item := NewShrinkVariance("code-84", "name-338")
	if err := item.MoveTo(ShrinkVarianceStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkVarianceStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkVarianceRejectsMovesFromFailed(t *testing.T) {
	item := NewShrinkVariance("code-84", "name-338")
	item.Status = ShrinkVarianceStatusFailed
	if err := item.MoveTo(ShrinkVarianceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryShrinkVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkVarianceStore()
	item := NewShrinkVariance("code-84", "name-338")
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

func TestShrinkVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkVarianceEngine(flags.NewRegistry())
	item := NewShrinkVariance("code-84", "name-338")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
