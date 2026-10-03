package attributiongroup

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedAttributionThresholdStartsInProposed(t *testing.T) {
	item := NewBatchedAttributionThreshold("code-961", "label-784")
	if got, want := item.Status, BatchedAttributionThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedAttributionThresholdMovesToApproved(t *testing.T) {
	item := NewBatchedAttributionThreshold("code-961", "label-784")
	if err := item.MoveTo(BatchedAttributionThresholdStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedAttributionThresholdStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedAttributionThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBatchedAttributionThreshold("code-961", "label-784")
	item.Status = BatchedAttributionThresholdStatusWithdrawn
	if err := item.MoveTo(BatchedAttributionThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedAttributionThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedAttributionThresholdStore()
	item := NewBatchedAttributionThreshold("code-961", "label-784")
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

func TestBatchedAttributionThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedAttributionThresholdEngine(flags.NewRegistry())
	item := NewBatchedAttributionThreshold("code-961", "label-784")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
