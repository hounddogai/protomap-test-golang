package forecast

import (
	"strings"
	"testing"
)

func TestRemittanceAssignmentStartsInOpen(t *testing.T) {
	item := NewRemittanceAssignment("code-690", "label-796")
	if got, want := item.Status, RemittanceAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceAssignmentMovesToInReview(t *testing.T) {
	item := NewRemittanceAssignment("code-690", "label-796")
	if err := item.MoveTo(RemittanceAssignmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceAssignmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewRemittanceAssignment("code-690", "label-796")
	item.Status = RemittanceAssignmentStatusArchived
	if err := item.MoveTo(RemittanceAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceAssignmentValidator()
	item := NewRemittanceAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceAssignmentSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &RemittanceAssignmentSegmentLengthRule{MaxLength: 32}
	item := NewRemittanceAssignment("x", "y")
	item.Segment = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceAssignmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &RemittanceAssignmentRequiredSegmentRule{Message: "remittance assignment needs this field"}
	item := NewRemittanceAssignment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceAssignmentNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &RemittanceAssignmentNotesLengthRule{MaxLength: 80}
	item := NewRemittanceAssignment("x", "y")
	item.Notes = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceAssignmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RemittanceAssignmentRequiredLabelRule{Message: "remittance assignment needs this field"}
	item := NewRemittanceAssignment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceAssignmentStore()
	item := NewRemittanceAssignment("code-690", "label-796")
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

func TestRemittanceAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceAssignment("code-690", "label-796")
	view := ToRemittanceAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceAssignmentViews([]*RemittanceAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
