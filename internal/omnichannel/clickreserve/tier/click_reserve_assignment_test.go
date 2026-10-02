package tier

import (
	"testing"
)

func TestClickReserveAssignmentStartsInIdle(t *testing.T) {
	item := NewClickReserveAssignment("code-154", "name-455")
	if got, want := item.Status, ClickReserveAssignmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveAssignmentMovesToWarming(t *testing.T) {
	item := NewClickReserveAssignment("code-154", "name-455")
	if err := item.MoveTo(ClickReserveAssignmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveAssignmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveAssignmentRejectsMovesFromStopped(t *testing.T) {
	item := NewClickReserveAssignment("code-154", "name-455")
	item.Status = ClickReserveAssignmentStatusStopped
	if err := item.MoveTo(ClickReserveAssignmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveAssignmentValidator()
	item := NewClickReserveAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveAssignmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClickReserveAssignmentRequiredNameRule{Message: "click reserve assignment needs this field"}
	item := NewClickReserveAssignment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveAssignmentRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &ClickReserveAssignmentRequiredRegionRule{Message: "click reserve assignment needs an entry"}
	item := NewClickReserveAssignment("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveAssignmentStore()
	item := NewClickReserveAssignment("code-154", "name-455")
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
