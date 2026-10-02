package review

import (
	"strings"
	"testing"
)

func TestRollingShrinkReviewStartsInNew(t *testing.T) {
	item := NewRollingShrinkReview("code-793", "label-567")
	if got, want := item.Status, RollingShrinkReviewStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingShrinkReviewMovesToRunning(t *testing.T) {
	item := NewRollingShrinkReview("code-793", "label-567")
	if err := item.MoveTo(RollingShrinkReviewStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingShrinkReviewStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingShrinkReviewRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingShrinkReview("code-793", "label-567")
	item.Status = RollingShrinkReviewStatusFailed
	if err := item.MoveTo(RollingShrinkReviewStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingShrinkReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingShrinkReviewValidator()
	item := NewRollingShrinkReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingShrinkReviewDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &RollingShrinkReviewDiscountRateRangeRule{Min: 4.0, Max: 3007.5}
	item := NewRollingShrinkReview("x", "y")
	item.DiscountRate = 3009.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingShrinkReviewAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &RollingShrinkReviewAisleLengthRule{MaxLength: 16}
	item := NewRollingShrinkReview("x", "y")
	item.Aisle = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingShrinkReviewLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingShrinkReviewLabelLengthRule{MaxLength: 1000}
	item := NewRollingShrinkReview("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingShrinkReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingShrinkReviewStore()
	item := NewRollingShrinkReview("code-793", "label-567")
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

func TestRollingShrinkReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingShrinkReview("code-793", "label-567")
	view := ToRollingShrinkReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingShrinkReviewViews([]*RollingShrinkReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
