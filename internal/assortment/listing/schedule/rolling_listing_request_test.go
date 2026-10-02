package schedule

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingListingRequestStartsInNew(t *testing.T) {
	item := NewRollingListingRequest("code-445", "name-640")
	if got, want := item.Status, RollingListingRequestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingListingRequestMovesToDone(t *testing.T) {
	item := NewRollingListingRequest("code-445", "name-640")
	if err := item.MoveTo(RollingListingRequestStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingListingRequestStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingListingRequestRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingListingRequest("code-445", "name-640")
	item.Status = RollingListingRequestStatusFailed
	if err := item.MoveTo(RollingListingRequestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRollingListingRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingListingRequestStore()
	item := NewRollingListingRequest("code-445", "name-640")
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

func TestRollingListingRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingListingRequestEngine(flags.NewRegistry())
	item := NewRollingListingRequest("code-445", "name-640")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
