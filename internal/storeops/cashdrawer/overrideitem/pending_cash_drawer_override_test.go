package overrideitem

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingCashDrawerOverrideStartsInOpen(t *testing.T) {
	item := NewPendingCashDrawerOverride("code-755", "label-346")
	if got, want := item.Status, PendingCashDrawerOverrideStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingCashDrawerOverrideMovesToInReview(t *testing.T) {
	item := NewPendingCashDrawerOverride("code-755", "label-346")
	if err := item.MoveTo(PendingCashDrawerOverrideStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingCashDrawerOverrideStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerOverrideRejectsMovesFromArchived(t *testing.T) {
	item := NewPendingCashDrawerOverride("code-755", "label-346")
	item.Status = PendingCashDrawerOverrideStatusArchived
	if err := item.MoveTo(PendingCashDrawerOverrideStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingCashDrawerOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingCashDrawerOverrideStore()
	item := NewPendingCashDrawerOverride("code-755", "label-346")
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

func TestPendingCashDrawerOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingCashDrawerOverrideEngine(flags.NewRegistry())
	item := NewPendingCashDrawerOverride("code-755", "label-346")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
