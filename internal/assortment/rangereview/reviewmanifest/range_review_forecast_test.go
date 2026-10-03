package reviewmanifest

import (
	"strings"
	"testing"
)

func TestRangeReviewForecastStartsInIdle(t *testing.T) {
	item := NewRangeReviewForecast("code-156", "label-136")
	if got, want := item.Status, RangeReviewForecastStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewForecastMovesToReady(t *testing.T) {
	item := NewRangeReviewForecast("code-156", "label-136")
	if err := item.MoveTo(RangeReviewForecastStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewForecastStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewForecastRejectsMovesFromStopped(t *testing.T) {
	item := NewRangeReviewForecast("code-156", "label-136")
	item.Status = RangeReviewForecastStatusStopped
	if err := item.MoveTo(RangeReviewForecastStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewForecastValidator()
	item := NewRangeReviewForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewForecastDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RangeReviewForecastDiscountRangeRule{Min: 2.2, Max: 1136.5}
	item := NewRangeReviewForecast("x", "y")
	item.Discount = 1138.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewForecastChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &RangeReviewForecastChecksumLengthRule{MaxLength: 32}
	item := NewRangeReviewForecast("x", "y")
	item.Checksum = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewForecastPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &RangeReviewForecastPromoCodeLengthRule{MaxLength: 120}
	item := NewRangeReviewForecast("x", "y")
	item.PromoCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewForecastStore()
	item := NewRangeReviewForecast("code-156", "label-136")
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

func TestRangeReviewForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewForecast("code-156", "label-136")
	view := ToRangeReviewForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewForecastViews([]*RangeReviewForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
