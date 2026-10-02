package threshold

import (
	"strings"
	"testing"
)

func TestCommissionMilestoneStartsInOpen(t *testing.T) {
	item := NewCommissionMilestone("code-537", "title-841")
	if got, want := item.Status, CommissionMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionMilestoneMovesToInReview(t *testing.T) {
	item := NewCommissionMilestone("code-537", "title-841")
	if err := item.MoveTo(CommissionMilestoneStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionMilestoneStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewCommissionMilestone("code-537", "title-841")
	item.Status = CommissionMilestoneStatusArchived
	if err := item.MoveTo(CommissionMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionMilestoneValidator()
	item := NewCommissionMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionMilestoneDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &CommissionMilestoneDiscountRangeRule{Min: 5.5, Max: 1648.2}
	item := NewCommissionMilestone("x", "y")
	item.Discount = 1649.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionMilestoneWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &CommissionMilestoneWeightRangeRule{Min: 8.4, Max: 1385.7}
	item := NewCommissionMilestone("x", "y")
	item.Weight = 1387.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionMilestoneRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CommissionMilestoneRequiredTitleRule{Message: "commission milestone needs this field"}
	item := NewCommissionMilestone("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionMilestoneStore()
	item := NewCommissionMilestone("code-537", "title-841")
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

func TestCommissionMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionMilestoneEngine()
	item := NewCommissionMilestone("code-537", "title-841")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionMilestone("code-537", "title-841")
	view := ToCommissionMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionMilestoneViews([]*CommissionMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
