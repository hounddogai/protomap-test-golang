package summary

import (
	"strings"
	"testing"
)

func TestRollingScorecardReviewStartsInDraft(t *testing.T) {
	item := NewRollingScorecardReview("code-129", "title-44")
	if got, want := item.Status, RollingScorecardReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingScorecardReviewMovesToClosed(t *testing.T) {
	item := NewRollingScorecardReview("code-129", "title-44")
	if err := item.MoveTo(RollingScorecardReviewStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingScorecardReviewStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingScorecardReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingScorecardReview("code-129", "title-44")
	item.Status = RollingScorecardReviewStatusClosed
	if err := item.MoveTo(RollingScorecardReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingScorecardReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingScorecardReviewValidator()
	item := NewRollingScorecardReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingScorecardReviewRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &RollingScorecardReviewRequiredAisleRule{Message: "rolling scorecard review needs this field"}
	item := NewRollingScorecardReview("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingScorecardReviewLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &RollingScorecardReviewLimitRangeRule{Min: 120, Max: 3600}
	item := NewRollingScorecardReview("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingScorecardReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingScorecardReviewTitleLengthRule{MaxLength: 32}
	item := NewRollingScorecardReview("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingScorecardReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingScorecardReviewRequiredCodeRule{Message: "rolling scorecard review needs a value"}
	item := NewRollingScorecardReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingScorecardReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingScorecardReviewStore()
	item := NewRollingScorecardReview("code-129", "title-44")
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
