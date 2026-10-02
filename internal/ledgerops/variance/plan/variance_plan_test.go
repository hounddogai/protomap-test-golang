package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVariancePlanStartsInProposed(t *testing.T) {
	item := NewVariancePlan("code-464", "title-39")
	if got, want := item.Status, VariancePlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVariancePlanMovesToApproved(t *testing.T) {
	item := NewVariancePlan("code-464", "title-39")
	if err := item.MoveTo(VariancePlanStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VariancePlanStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVariancePlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewVariancePlan("code-464", "title-39")
	item.Status = VariancePlanStatusWithdrawn
	if err := item.MoveTo(VariancePlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryVariancePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVariancePlanStore()
	item := NewVariancePlan("code-464", "title-39")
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

func TestVariancePlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVariancePlanEngine(flags.NewRegistry())
	item := NewVariancePlan("code-464", "title-39")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVariancePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVariancePlan("code-464", "title-39")
	view := ToVariancePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVariancePlanViews([]*VariancePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
