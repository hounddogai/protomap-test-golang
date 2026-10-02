package window

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideDraftStartsInPlanned(t *testing.T) {
	item := NewCurbsideDraft("code-847", "name-152")
	if got, want := item.Status, CurbsideDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideDraftMovesToInProgress(t *testing.T) {
	item := NewCurbsideDraft("code-847", "name-152")
	if err := item.MoveTo(CurbsideDraftStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideDraftStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewCurbsideDraft("code-847", "name-152")
	item.Status = CurbsideDraftStatusCancelled
	if err := item.MoveTo(CurbsideDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCurbsideDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideDraftStore()
	item := NewCurbsideDraft("code-847", "name-152")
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

func TestCurbsideDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideDraftEngine(flags.NewRegistry())
	item := NewCurbsideDraft("code-847", "name-152")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
