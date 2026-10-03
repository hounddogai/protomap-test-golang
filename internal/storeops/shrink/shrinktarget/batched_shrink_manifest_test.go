package shrinktarget

import (
	"testing"
)

func TestBatchedShrinkManifestStartsInCreated(t *testing.T) {
	item := NewBatchedShrinkManifest("code-28", "label-73")
	if got, want := item.Status, BatchedShrinkManifestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedShrinkManifestMovesToValidated(t *testing.T) {
	item := NewBatchedShrinkManifest("code-28", "label-73")
	if err := item.MoveTo(BatchedShrinkManifestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedShrinkManifestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedShrinkManifestRejectsMovesFromRetired(t *testing.T) {
	item := NewBatchedShrinkManifest("code-28", "label-73")
	item.Status = BatchedShrinkManifestStatusRetired
	if err := item.MoveTo(BatchedShrinkManifestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedShrinkManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedShrinkManifestStore()
	item := NewBatchedShrinkManifest("code-28", "label-73")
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

func TestBatchedShrinkManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedShrinkManifestEngine()
	item := NewBatchedShrinkManifest("code-28", "label-73")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
