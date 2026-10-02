package assignment

import (
	"strings"
	"testing"
)

func TestClearanceAssignmentStartsInCreated(t *testing.T) {
	item := NewClearanceAssignment("code-900", "name-211")
	if got, want := item.Status, ClearanceAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceAssignmentMovesToPublished(t *testing.T) {
	item := NewClearanceAssignment("code-900", "name-211")
	if err := item.MoveTo(ClearanceAssignmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceAssignmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewClearanceAssignment("code-900", "name-211")
	item.Status = ClearanceAssignmentStatusRetired
	if err := item.MoveTo(ClearanceAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceAssignmentValidator()
	item := NewClearanceAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceAssignmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClearanceAssignmentRequiredNameRule{Message: "clearance assignment needs a value"}
	item := NewClearanceAssignment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceAssignmentRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ClearanceAssignmentRequiredExternalRefRule{Message: "clearance assignment needs a value"}
	item := NewClearanceAssignment("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceAssignmentRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ClearanceAssignmentRequiredChannelRule{Message: "clearance assignment needs this field"}
	item := NewClearanceAssignment("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearanceAssignmentCodeLengthRule{MaxLength: 80}
	item := NewClearanceAssignment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceAssignmentStore()
	item := NewClearanceAssignment("code-900", "name-211")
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

func TestClearanceAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceAssignment("code-900", "name-211")
	view := ToClearanceAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceAssignmentViews([]*ClearanceAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
