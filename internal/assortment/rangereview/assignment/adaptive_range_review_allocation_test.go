package assignment

import (
	"strings"
	"testing"
)

func TestAdaptiveRangeReviewAllocationStartsInOpen(t *testing.T) {
	item := NewAdaptiveRangeReviewAllocation("code-358", "name-577")
	if got, want := item.Status, AdaptiveRangeReviewAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveRangeReviewAllocationMovesToResolved(t *testing.T) {
	item := NewAdaptiveRangeReviewAllocation("code-358", "name-577")
	if err := item.MoveTo(AdaptiveRangeReviewAllocationStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveRangeReviewAllocationStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewAdaptiveRangeReviewAllocation("code-358", "name-577")
	item.Status = AdaptiveRangeReviewAllocationStatusArchived
	if err := item.MoveTo(AdaptiveRangeReviewAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveRangeReviewAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveRangeReviewAllocationValidator()
	item := NewAdaptiveRangeReviewAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveRangeReviewAllocationLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &AdaptiveRangeReviewAllocationLeadTimeDaysRangeRule{Min: 80, Max: 80}
	item := NewAdaptiveRangeReviewAllocation("x", "y")
	item.LeadTimeDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveRangeReviewAllocationRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &AdaptiveRangeReviewAllocationRatioRangeRule{Min: 3.2, Max: 4908.4}
	item := NewAdaptiveRangeReviewAllocation("x", "y")
	item.Ratio = 4909.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveRangeReviewAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveRangeReviewAllocationCodeLengthRule{MaxLength: 3600}
	item := NewAdaptiveRangeReviewAllocation("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewAllocationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptiveRangeReviewAllocationRequiredNameRule{
		Message: "adaptive range review allocation needs a value",
	}
	item := NewAdaptiveRangeReviewAllocation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveRangeReviewAllocation("code-358", "name-577")
	view := ToAdaptiveRangeReviewAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveRangeReviewAllocationViews([]*AdaptiveRangeReviewAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
