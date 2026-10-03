package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationBaselineStartsInProposed(t *testing.T) {
	item := NewReconciliationBaseline("code-176", "label-968")
	if got, want := item.Status, ReconciliationBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationBaselineMovesToWithdrawn(t *testing.T) {
	item := NewReconciliationBaseline("code-176", "label-968")
	if err := item.MoveTo(ReconciliationBaselineStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationBaselineStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewReconciliationBaseline("code-176", "label-968")
	item.Status = ReconciliationBaselineStatusWithdrawn
	if err := item.MoveTo(ReconciliationBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryReconciliationBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationBaselineStore()
	item := NewReconciliationBaseline("code-176", "label-968")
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

func TestReconciliationBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationBaselineEngine(flags.NewRegistry())
	item := NewReconciliationBaseline("code-176", "label-968")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationBaseline("code-176", "label-968")
	view := ToReconciliationBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationBaselineViews([]*ReconciliationBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
