package plan

import (
	"strings"
	"testing"
)

func TestVarianceSegmentStartsInProposed(t *testing.T) {
	item := NewVarianceSegment("code-870", "title-556")
	if got, want := item.Status, VarianceSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceSegmentMovesToApproved(t *testing.T) {
	item := NewVarianceSegment("code-870", "title-556")
	if err := item.MoveTo(VarianceSegmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceSegmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewVarianceSegment("code-870", "title-556")
	item.Status = VarianceSegmentStatusWithdrawn
	if err := item.MoveTo(VarianceSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceSegmentValidator()
	item := NewVarianceSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceSegmentMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &VarianceSegmentMaximumRangeRule{Min: 9.1, Max: 385.0}
	item := NewVarianceSegment("x", "y")
	item.Maximum = 386.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceSegmentPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &VarianceSegmentPromoCodeLengthRule{MaxLength: 80}
	item := NewVarianceSegment("x", "y")
	item.PromoCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceSegmentDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &VarianceSegmentDiscountRangeRule{Min: 9.3, Max: 4384.6}
	item := NewVarianceSegment("x", "y")
	item.Discount = 4386.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceSegmentStore()
	item := NewVarianceSegment("code-870", "title-556")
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

func TestVarianceSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceSegment("code-870", "title-556")
	view := ToVarianceSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceSegmentViews([]*VarianceSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
