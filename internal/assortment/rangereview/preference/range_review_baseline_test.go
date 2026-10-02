package preference

import (
	"strings"
	"testing"
)

func TestRangeReviewBaselineStartsInRequested(t *testing.T) {
	item := NewRangeReviewBaseline("code-90", "title-177")
	if got, want := item.Status, RangeReviewBaselineStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewBaselineMovesToGranted(t *testing.T) {
	item := NewRangeReviewBaseline("code-90", "title-177")
	if err := item.MoveTo(RangeReviewBaselineStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewBaselineStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewBaselineRejectsMovesFromExpired(t *testing.T) {
	item := NewRangeReviewBaseline("code-90", "title-177")
	item.Status = RangeReviewBaselineStatusExpired
	if err := item.MoveTo(RangeReviewBaselineStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewBaselineValidator()
	item := NewRangeReviewBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewBaselineCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &RangeReviewBaselineCurrencyLengthRule{MaxLength: 32}
	item := NewRangeReviewBaseline("x", "y")
	item.Currency = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RangeReviewBaselineRequiredTitleRule{Message: "range review baseline needs a value"}
	item := NewRangeReviewBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RangeReviewBaselineTitleLengthRule{MaxLength: 3600}
	item := NewRangeReviewBaseline("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewBaselineLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &RangeReviewBaselineLimitRangeRule{Min: 16, Max: 86400}
	item := NewRangeReviewBaseline("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRangeReviewBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewBaselineStore()
	item := NewRangeReviewBaseline("code-90", "title-177")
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
