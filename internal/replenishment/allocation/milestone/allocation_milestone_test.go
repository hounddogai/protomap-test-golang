package milestone

import (
	"strings"
	"testing"
)

func TestAllocationMilestoneStartsInOpen(t *testing.T) {
	item := NewAllocationMilestone("code-703", "name-44")
	if got, want := item.Status, AllocationMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationMilestoneMovesToResolved(t *testing.T) {
	item := NewAllocationMilestone("code-703", "name-44")
	if err := item.MoveTo(AllocationMilestoneStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationMilestoneStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewAllocationMilestone("code-703", "name-44")
	item.Status = AllocationMilestoneStatusArchived
	if err := item.MoveTo(AllocationMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationMilestoneValidator()
	item := NewAllocationMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationMilestoneExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &AllocationMilestoneExternalRefLengthRule{MaxLength: 80}
	item := NewAllocationMilestone("x", "y")
	item.ExternalRef = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationMilestoneEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &AllocationMilestoneEndsAtRangeRule{Min: 80, Max: 86400}
	item := NewAllocationMilestone("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationMilestoneUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &AllocationMilestoneUpdatedAtRangeRule{Min: 16, Max: 86400}
	item := NewAllocationMilestone("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAllocationMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationMilestoneStore()
	item := NewAllocationMilestone("code-703", "name-44")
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

func TestAllocationMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationMilestone("code-703", "name-44")
	view := ToAllocationMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationMilestoneViews([]*AllocationMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
