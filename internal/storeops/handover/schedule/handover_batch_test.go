package schedule

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverBatchStartsInIdle(t *testing.T) {
	item := NewHandoverBatch("code-166", "title-99")
	if got, want := item.Status, HandoverBatchStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverBatchMovesToWarming(t *testing.T) {
	item := NewHandoverBatch("code-166", "title-99")
	if err := item.MoveTo(HandoverBatchStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverBatchStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverBatchRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoverBatch("code-166", "title-99")
	item.Status = HandoverBatchStatusStopped
	if err := item.MoveTo(HandoverBatchStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryHandoverBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverBatchStore()
	item := NewHandoverBatch("code-166", "title-99")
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

func TestHandoverBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverBatchEngine(flags.NewRegistry())
	item := NewHandoverBatch("code-166", "title-99")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
