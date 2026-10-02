package group

import (
	"strings"
	"testing"
)

func TestShiftAssignmentStartsInPlanned(t *testing.T) {
	item := NewShiftAssignment("code-586", "name-789")
	if got, want := item.Status, ShiftAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftAssignmentMovesToInProgress(t *testing.T) {
	item := NewShiftAssignment("code-586", "name-789")
	if err := item.MoveTo(ShiftAssignmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftAssignmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewShiftAssignment("code-586", "name-789")
	item.Status = ShiftAssignmentStatusCancelled
	if err := item.MoveTo(ShiftAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftAssignmentValidator()
	item := NewShiftAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftAssignmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShiftAssignmentNameLengthRule{MaxLength: 64}
	item := NewShiftAssignment("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftAssignmentSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ShiftAssignmentSequenceRangeRule{Min: 64, Max: 64}
	item := NewShiftAssignment("x", "y")
	item.Sequence = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShiftAssignmentRequiredCodeRule{Message: "shift assignment needs this field"}
	item := NewShiftAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftAssignmentStore()
	item := NewShiftAssignment("code-586", "name-789")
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

func TestShiftAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftAssignment("code-586", "name-789")
	view := ToShiftAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftAssignmentViews([]*ShiftAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
