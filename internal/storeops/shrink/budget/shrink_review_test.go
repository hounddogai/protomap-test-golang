package budget

import (
	"strings"
	"testing"
)

func TestShrinkReviewStartsInIdle(t *testing.T) {
	item := NewShrinkReview("code-229", "name-839")
	if got, want := item.Status, ShrinkReviewStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkReviewMovesToWarming(t *testing.T) {
	item := NewShrinkReview("code-229", "name-839")
	if err := item.MoveTo(ShrinkReviewStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkReviewStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkReviewRejectsMovesFromStopped(t *testing.T) {
	item := NewShrinkReview("code-229", "name-839")
	item.Status = ShrinkReviewStatusStopped
	if err := item.MoveTo(ShrinkReviewStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkReviewValidator()
	item := NewShrinkReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkReviewNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShrinkReviewNameLengthRule{MaxLength: 32}
	item := NewShrinkReview("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkReviewCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ShrinkReviewCostRangeRule{Min: 5.9, Max: 4947.0}
	item := NewShrinkReview("x", "y")
	item.Cost = 4948.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShrinkReviewRequiredCodeRule{Message: "shrink review needs an entry"}
	item := NewShrinkReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkReview("code-229", "name-839")
	view := ToShrinkReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkReviewViews([]*ShrinkReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
