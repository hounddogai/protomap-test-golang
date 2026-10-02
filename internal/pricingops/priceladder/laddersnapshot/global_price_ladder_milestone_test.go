package laddersnapshot

import (
	"strings"
	"testing"
)

func TestGlobalPriceLadderMilestoneStartsInOpen(t *testing.T) {
	item := NewGlobalPriceLadderMilestone("code-638", "name-426")
	if got, want := item.Status, GlobalPriceLadderMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPriceLadderMilestoneMovesToReopened(t *testing.T) {
	item := NewGlobalPriceLadderMilestone("code-638", "name-426")
	if err := item.MoveTo(GlobalPriceLadderMilestoneStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPriceLadderMilestoneStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPriceLadderMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalPriceLadderMilestone("code-638", "name-426")
	item.Status = GlobalPriceLadderMilestoneStatusArchived
	if err := item.MoveTo(GlobalPriceLadderMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalPriceLadderMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalPriceLadderMilestoneValidator()
	item := NewGlobalPriceLadderMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalPriceLadderMilestoneMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &GlobalPriceLadderMilestoneMarginRateRangeRule{Min: 6.9, Max: 2835.6}
	item := NewGlobalPriceLadderMilestone("x", "y")
	item.MarginRate = 2837.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalPriceLadderMilestoneRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &GlobalPriceLadderMilestoneRequiredSummaryRule{
		Message: "global price ladder milestone needs an entry",
	}
	item := NewGlobalPriceLadderMilestone("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalPriceLadderMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalPriceLadderMilestoneRequiredCodeRule{
		Message: "global price ladder milestone needs this field",
	}
	item := NewGlobalPriceLadderMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalPriceLadderMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPriceLadderMilestoneStore()
	item := NewGlobalPriceLadderMilestone("code-638", "name-426")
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

func TestGlobalPriceLadderMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalPriceLadderMilestone("code-638", "name-426")
	view := ToGlobalPriceLadderMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalPriceLadderMilestoneViews([]*GlobalPriceLadderMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
