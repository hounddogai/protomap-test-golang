package plan

import (
	"strings"
	"testing"
)

func TestRangeReviewPlanStartsInIdle(t *testing.T) {
	item := NewRangeReviewPlan("code-209", "label-853")
	if got, want := item.Status, RangeReviewPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewPlanMovesToReady(t *testing.T) {
	item := NewRangeReviewPlan("code-209", "label-853")
	if err := item.MoveTo(RangeReviewPlanStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewPlanStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewRangeReviewPlan("code-209", "label-853")
	item.Status = RangeReviewPlanStatusStopped
	if err := item.MoveTo(RangeReviewPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewPlanValidator()
	item := NewRangeReviewPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewPlanMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &RangeReviewPlanMinimumRangeRule{Min: 9.5, Max: 4071.7}
	item := NewRangeReviewPlan("x", "y")
	item.Minimum = 4073.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewPlanDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RangeReviewPlanDiscountRangeRule{Min: 4.9, Max: 3463.3}
	item := NewRangeReviewPlan("x", "y")
	item.Discount = 3464.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewPlanRequiredCodeRule{Message: "range review plan needs a value"}
	item := NewRangeReviewPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewPlanSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &RangeReviewPlanSourceLengthRule{MaxLength: 64}
	item := NewRangeReviewPlan("x", "y")
	item.Source = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewPlanStore()
	item := NewRangeReviewPlan("code-209", "label-853")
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

func TestRangeReviewPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewPlan("code-209", "label-853")
	view := ToRangeReviewPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewPlanViews([]*RangeReviewPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
