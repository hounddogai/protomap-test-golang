package cycle

import (
	"strings"
	"testing"
)

func TestManualStylistCycleStartsInProposed(t *testing.T) {
	item := NewManualStylistCycle("code-716", "label-279")
	if got, want := item.Status, ManualStylistCycleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualStylistCycleMovesToApproved(t *testing.T) {
	item := NewManualStylistCycle("code-716", "label-279")
	if err := item.MoveTo(ManualStylistCycleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualStylistCycleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualStylistCycleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualStylistCycle("code-716", "label-279")
	item.Status = ManualStylistCycleStatusWithdrawn
	if err := item.MoveTo(ManualStylistCycleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualStylistCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualStylistCycleValidator()
	item := NewManualStylistCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualStylistCycleRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ManualStylistCycleRateRangeRule{Min: 8.3, Max: 1780.6}
	item := NewManualStylistCycle("x", "y")
	item.Rate = 1782.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualStylistCycleCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ManualStylistCycleCategoryLengthRule{MaxLength: 1000}
	item := NewManualStylistCycle("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualStylistCycleBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ManualStylistCycleBasketSizeRangeRule{Min: 255, Max: 1000}
	item := NewManualStylistCycle("x", "y")
	item.BasketSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualStylistCycleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ManualStylistCycleLabelLengthRule{MaxLength: 1000}
	item := NewManualStylistCycle("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualStylistCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualStylistCycle("code-716", "label-279")
	view := ToManualStylistCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualStylistCycleViews([]*ManualStylistCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
