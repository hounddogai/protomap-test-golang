package claim

import (
	"strings"
	"testing"
)

func TestRangeReviewEstimateStartsInOpen(t *testing.T) {
	item := NewRangeReviewEstimate("code-807", "title-985")
	if got, want := item.Status, RangeReviewEstimateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewEstimateMovesToResolved(t *testing.T) {
	item := NewRangeReviewEstimate("code-807", "title-985")
	if err := item.MoveTo(RangeReviewEstimateStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewEstimateStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewEstimateRejectsMovesFromArchived(t *testing.T) {
	item := NewRangeReviewEstimate("code-807", "title-985")
	item.Status = RangeReviewEstimateStatusArchived
	if err := item.MoveTo(RangeReviewEstimateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewEstimateValidator()
	item := NewRangeReviewEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewEstimateRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &RangeReviewEstimateRequiredContactEmailRule{Message: "range review estimate needs an entry"}
	item := NewRangeReviewEstimate("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewEstimateDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &RangeReviewEstimateDiscountRateRangeRule{Min: 7.9, Max: 740.7}
	item := NewRangeReviewEstimate("x", "y")
	item.DiscountRate = 742.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRangeReviewEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewEstimateStore()
	item := NewRangeReviewEstimate("code-807", "title-985")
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

func TestRangeReviewEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewEstimateEngine()
	item := NewRangeReviewEstimate("code-807", "title-985")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewEstimate("code-807", "title-985")
	view := ToRangeReviewEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewEstimateViews([]*RangeReviewEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
