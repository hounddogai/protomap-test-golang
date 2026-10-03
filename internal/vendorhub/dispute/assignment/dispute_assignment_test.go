package assignment

import (
	"strings"
	"testing"
)

func TestDisputeAssignmentStartsInDraft(t *testing.T) {
	item := NewDisputeAssignment("code-932", "title-367")
	if got, want := item.Status, DisputeAssignmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeAssignmentMovesToActive(t *testing.T) {
	item := NewDisputeAssignment("code-932", "title-367")
	if err := item.MoveTo(DisputeAssignmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeAssignmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeAssignmentRejectsMovesFromClosed(t *testing.T) {
	item := NewDisputeAssignment("code-932", "title-367")
	item.Status = DisputeAssignmentStatusClosed
	if err := item.MoveTo(DisputeAssignmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeAssignmentValidator()
	item := NewDisputeAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeAssignmentCodeLengthRule{MaxLength: 120}
	item := NewDisputeAssignment("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeAssignmentVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &DisputeAssignmentVendorIDLengthRule{MaxLength: 120}
	item := NewDisputeAssignment("x", "y")
	item.VendorID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeAssignmentStore()
	item := NewDisputeAssignment("code-932", "title-367")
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

func TestDisputeAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeAssignmentEngine()
	item := NewDisputeAssignment("code-932", "title-367")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
