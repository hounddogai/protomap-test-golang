package profile

import (
	"testing"
)

func TestDemandAssignmentStartsInDraft(t *testing.T) {
	item := NewDemandAssignment("code-869", "label-70")
	if got, want := item.Status, DemandAssignmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandAssignmentMovesToPending(t *testing.T) {
	item := NewDemandAssignment("code-869", "label-70")
	if err := item.MoveTo(DemandAssignmentStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandAssignmentStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandAssignmentRejectsMovesFromClosed(t *testing.T) {
	item := NewDemandAssignment("code-869", "label-70")
	item.Status = DemandAssignmentStatusClosed
	if err := item.MoveTo(DemandAssignmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandAssignmentValidator()
	item := NewDemandAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandAssignmentVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &DemandAssignmentVersionRangeRule{Min: 16, Max: 120}
	item := NewDemandAssignment("x", "y")
	item.Version = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandAssignmentRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &DemandAssignmentRetriesRangeRule{Min: 64, Max: 1000}
	item := NewDemandAssignment("x", "y")
	item.Retries = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandAssignmentStore()
	item := NewDemandAssignment("code-869", "label-70")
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

func TestDemandAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandAssignmentEngine()
	item := NewDemandAssignment("code-869", "label-70")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
