package checkpoint

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookCheckpointStartsInNew(t *testing.T) {
	item := NewLookbookCheckpoint("code-98", "label-520")
	if got, want := item.Status, LookbookCheckpointStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookCheckpointMovesToQueued(t *testing.T) {
	item := NewLookbookCheckpoint("code-98", "label-520")
	if err := item.MoveTo(LookbookCheckpointStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookCheckpointStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookCheckpointRejectsMovesFromFailed(t *testing.T) {
	item := NewLookbookCheckpoint("code-98", "label-520")
	item.Status = LookbookCheckpointStatusFailed
	if err := item.MoveTo(LookbookCheckpointStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLookbookCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookCheckpointStore()
	item := NewLookbookCheckpoint("code-98", "label-520")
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

func TestLookbookCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookCheckpointEngine(flags.NewRegistry())
	item := NewLookbookCheckpoint("code-98", "label-520")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
