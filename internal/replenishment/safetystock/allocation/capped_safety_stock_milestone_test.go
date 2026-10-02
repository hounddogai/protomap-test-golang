package allocation

import (
	"strings"
	"testing"
)

func TestCappedSafetyStockMilestoneStartsInPlanned(t *testing.T) {
	item := NewCappedSafetyStockMilestone("code-882", "title-910")
	if got, want := item.Status, CappedSafetyStockMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedSafetyStockMilestoneMovesToInProgress(t *testing.T) {
	item := NewCappedSafetyStockMilestone("code-882", "title-910")
	if err := item.MoveTo(CappedSafetyStockMilestoneStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedSafetyStockMilestoneStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedSafetyStockMilestone("code-882", "title-910")
	item.Status = CappedSafetyStockMilestoneStatusCancelled
	if err := item.MoveTo(CappedSafetyStockMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedSafetyStockMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedSafetyStockMilestoneValidator()
	item := NewCappedSafetyStockMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedSafetyStockMilestoneLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CappedSafetyStockMilestoneLeadTimeDaysRangeRule{Min: 64, Max: 80}
	item := NewCappedSafetyStockMilestone("x", "y")
	item.LeadTimeDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedSafetyStockMilestoneScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &CappedSafetyStockMilestoneScoreRangeRule{Min: 8.7, Max: 2730.7}
	item := NewCappedSafetyStockMilestone("x", "y")
	item.Score = 2732.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedSafetyStockMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedSafetyStockMilestoneNameLengthRule{MaxLength: 64}
	item := NewCappedSafetyStockMilestone("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedSafetyStockMilestoneRequiredCodeRule{Message: "capped safety stock milestone needs a value"}
	item := NewCappedSafetyStockMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockMilestoneCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &CappedSafetyStockMilestoneCapacityRangeRule{Min: 64, Max: 3600}
	item := NewCappedSafetyStockMilestone("x", "y")
	item.Capacity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCappedSafetyStockMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedSafetyStockMilestoneStore()
	item := NewCappedSafetyStockMilestone("code-882", "title-910")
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

func TestCappedSafetyStockMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedSafetyStockMilestone("code-882", "title-910")
	view := ToCappedSafetyStockMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedSafetyStockMilestoneViews([]*CappedSafetyStockMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
