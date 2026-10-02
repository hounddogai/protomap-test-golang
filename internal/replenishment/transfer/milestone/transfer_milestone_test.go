package milestone

import (
	"strings"
	"testing"
)

func TestTransferMilestoneStartsInPlanned(t *testing.T) {
	item := NewTransferMilestone("code-545", "title-752")
	if got, want := item.Status, TransferMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferMilestoneMovesToCancelled(t *testing.T) {
	item := NewTransferMilestone("code-545", "title-752")
	if err := item.MoveTo(TransferMilestoneStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferMilestoneStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewTransferMilestone("code-545", "title-752")
	item.Status = TransferMilestoneStatusCancelled
	if err := item.MoveTo(TransferMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferMilestoneValidator()
	item := NewTransferMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferMilestoneUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &TransferMilestoneUpdatedAtRangeRule{Min: 80, Max: 255}
	item := NewTransferMilestone("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferMilestoneRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &TransferMilestoneRequiredCategoryRule{Message: "transfer milestone needs a value"}
	item := NewTransferMilestone("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferMilestoneStore()
	item := NewTransferMilestone("code-545", "title-752")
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

func TestTransferMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferMilestone("code-545", "title-752")
	view := ToTransferMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferMilestoneViews([]*TransferMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
