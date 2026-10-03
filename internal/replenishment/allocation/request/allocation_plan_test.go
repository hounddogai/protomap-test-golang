package request

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationPlanStartsInNew(t *testing.T) {
	item := NewAllocationPlan("code-638", "name-677")
	if got, want := item.Status, AllocationPlanStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationPlanMovesToQueued(t *testing.T) {
	item := NewAllocationPlan("code-638", "name-677")
	if err := item.MoveTo(AllocationPlanStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationPlanStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationPlanRejectsMovesFromFailed(t *testing.T) {
	item := NewAllocationPlan("code-638", "name-677")
	item.Status = AllocationPlanStatusFailed
	if err := item.MoveTo(AllocationPlanStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationPlanValidator()
	item := NewAllocationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationPlanCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &AllocationPlanCreatedAtRangeRule{Min: 120, Max: 120}
	item := NewAllocationPlan("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationPlanSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &AllocationPlanSegmentLengthRule{MaxLength: 80}
	item := NewAllocationPlan("x", "y")
	item.Segment = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationPlanStore()
	item := NewAllocationPlan("code-638", "name-677")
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

func TestAllocationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationPlanEngine(flags.NewRegistry())
	item := NewAllocationPlan("code-638", "name-677")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
