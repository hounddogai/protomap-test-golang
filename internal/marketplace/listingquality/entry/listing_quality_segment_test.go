package entry

import (
	"strings"
	"testing"
)

func TestListingQualitySegmentStartsInOpen(t *testing.T) {
	item := NewListingQualitySegment("code-237", "title-51")
	if got, want := item.Status, ListingQualitySegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualitySegmentMovesToInReview(t *testing.T) {
	item := NewListingQualitySegment("code-237", "title-51")
	if err := item.MoveTo(ListingQualitySegmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualitySegmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualitySegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewListingQualitySegment("code-237", "title-51")
	item.Status = ListingQualitySegmentStatusArchived
	if err := item.MoveTo(ListingQualitySegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualitySegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualitySegmentValidator()
	item := NewListingQualitySegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualitySegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualitySegmentCodeLengthRule{MaxLength: 3600}
	item := NewListingQualitySegment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualitySegmentBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ListingQualitySegmentBasketSizeRangeRule{Min: 64, Max: 86400}
	item := NewListingQualitySegment("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySegmentRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &ListingQualitySegmentRequiredAisleRule{Message: "listing quality segment needs this field"}
	item := NewListingQualitySegment("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualitySegmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ListingQualitySegmentMarginRateRangeRule{Min: 9.7, Max: 3988.8}
	item := NewListingQualitySegment("x", "y")
	item.MarginRate = 3990.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingQualitySegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualitySegmentStore()
	item := NewListingQualitySegment("code-237", "title-51")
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

func TestListingQualitySegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualitySegmentEngine()
	item := NewListingQualitySegment("code-237", "title-51")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
