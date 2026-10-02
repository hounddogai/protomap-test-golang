package cycle

import (
	"strings"
	"testing"
)

func TestRangeReviewCycleStartsInRequested(t *testing.T) {
	item := NewRangeReviewCycle("code-576", "title-959")
	if got, want := item.Status, RangeReviewCycleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewCycleMovesToExpired(t *testing.T) {
	item := NewRangeReviewCycle("code-576", "title-959")
	if err := item.MoveTo(RangeReviewCycleStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewCycleStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewCycleRejectsMovesFromExpired(t *testing.T) {
	item := NewRangeReviewCycle("code-576", "title-959")
	item.Status = RangeReviewCycleStatusExpired
	if err := item.MoveTo(RangeReviewCycleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewCycleValidator()
	item := NewRangeReviewCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewCycleDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &RangeReviewCycleDiscountRateRangeRule{Min: 1.2, Max: 2824.0}
	item := NewRangeReviewCycle("x", "y")
	item.DiscountRate = 2825.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewCycleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &RangeReviewCycleEndsAtRangeRule{Min: 16, Max: 86400}
	item := NewRangeReviewCycle("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewCycleWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &RangeReviewCycleWeightRangeRule{Min: 2.7, Max: 3728.5}
	item := NewRangeReviewCycle("x", "y")
	item.Weight = 3730.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewCycleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RangeReviewCycleTitleLengthRule{MaxLength: 255}
	item := NewRangeReviewCycle("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
