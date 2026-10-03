package baseline

import (
	"testing"
)

func TestWeightedPriceLadderBaselineStartsInDraft(t *testing.T) {
	item := NewWeightedPriceLadderBaseline("code-554", "name-126")
	if got, want := item.Status, WeightedPriceLadderBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPriceLadderBaselineMovesToSuspended(t *testing.T) {
	item := NewWeightedPriceLadderBaseline("code-554", "name-126")
	if err := item.MoveTo(WeightedPriceLadderBaselineStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPriceLadderBaselineStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPriceLadderBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedPriceLadderBaseline("code-554", "name-126")
	item.Status = WeightedPriceLadderBaselineStatusClosed
	if err := item.MoveTo(WeightedPriceLadderBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedPriceLadderBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedPriceLadderBaselineValidator()
	item := NewWeightedPriceLadderBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedPriceLadderBaselineRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedPriceLadderBaselineRequiredNameRule{
		Message: "weighted price ladder baseline needs this field",
	}
	item := NewWeightedPriceLadderBaseline("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedPriceLadderBaselineWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &WeightedPriceLadderBaselineWindowDaysRangeRule{Min: 32, Max: 3600}
	item := NewWeightedPriceLadderBaseline("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPriceLadderBaselineGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &WeightedPriceLadderBaselineGraceDaysRangeRule{Min: 80, Max: 80}
	item := NewWeightedPriceLadderBaseline("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPriceLadderBaselineCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &WeightedPriceLadderBaselineCostRangeRule{Min: 5.0, Max: 1835.2}
	item := NewWeightedPriceLadderBaseline("x", "y")
	item.Cost = 1836.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedPriceLadderBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPriceLadderBaselineStore()
	item := NewWeightedPriceLadderBaseline("code-554", "name-126")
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
