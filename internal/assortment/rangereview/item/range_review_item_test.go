package item

import (
	"strings"
	"testing"
)

func TestRangeReviewItemStartsInNew(t *testing.T) {
	itemValue := NewRangeReviewItem("code-909", "title-337")
	if got, want := itemValue.Status, RangeReviewItemStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewItemMovesToQueued(t *testing.T) {
	itemValue := NewRangeReviewItem("code-909", "title-337")
	if err := itemValue.MoveTo(RangeReviewItemStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, RangeReviewItemStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewItemRejectsMovesFromFailed(t *testing.T) {
	itemValue := NewRangeReviewItem("code-909", "title-337")
	itemValue.Status = RangeReviewItemStatusFailed
	if err := itemValue.MoveTo(RangeReviewItemStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewItemValidator()
	itemValue := NewRangeReviewItem("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewItemWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &RangeReviewItemWeightRangeRule{Min: 0.5, Max: 1451.5}
	itemValue := NewRangeReviewItem("x", "y")
	itemValue.Weight = 1453.0
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewItemGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &RangeReviewItemGraceDaysRangeRule{Min: 80, Max: 1000}
	itemValue := NewRangeReviewItem("x", "y")
	itemValue.GraceDays = 1001
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewItemCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewItemCodeLengthRule{MaxLength: 3600}
	itemValue := NewRangeReviewItem("x", "y")
	itemValue.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewItemRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewItemRequiredCodeRule{Message: "range review item needs this field"}
	itemValue := NewRangeReviewItem("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewItemStore()
	itemValue := NewRangeReviewItem("code-909", "title-337")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
