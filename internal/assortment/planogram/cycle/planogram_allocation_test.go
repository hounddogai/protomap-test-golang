package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramAllocationStartsInRequested(t *testing.T) {
	item := NewPlanogramAllocation("code-179", "label-655")
	if got, want := item.Status, PlanogramAllocationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramAllocationMovesToExpired(t *testing.T) {
	item := NewPlanogramAllocation("code-179", "label-655")
	if err := item.MoveTo(PlanogramAllocationStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramAllocationStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramAllocationRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramAllocation("code-179", "label-655")
	item.Status = PlanogramAllocationStatusExpired
	if err := item.MoveTo(PlanogramAllocationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPlanogramAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramAllocationStore()
	item := NewPlanogramAllocation("code-179", "label-655")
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

func TestPlanogramAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramAllocationEngine(flags.NewRegistry())
	item := NewPlanogramAllocation("code-179", "label-655")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramAllocation("code-179", "label-655")
	view := ToPlanogramAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramAllocationViews([]*PlanogramAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
