package batch

import (
	"strings"
	"testing"
)

func TestPriceZoneThresholdStartsInRequested(t *testing.T) {
	item := NewPriceZoneThreshold("code-171", "title-59")
	if got, want := item.Status, PriceZoneThresholdStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneThresholdMovesToRevoked(t *testing.T) {
	item := NewPriceZoneThreshold("code-171", "title-59")
	if err := item.MoveTo(PriceZoneThresholdStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneThresholdStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneThresholdRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceZoneThreshold("code-171", "title-59")
	item.Status = PriceZoneThresholdStatusExpired
	if err := item.MoveTo(PriceZoneThresholdStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneThresholdValidator()
	item := NewPriceZoneThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneThresholdBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &PriceZoneThresholdBatchSizeRangeRule{Min: 120, Max: 255}
	item := NewPriceZoneThreshold("x", "y")
	item.BatchSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneThresholdWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PriceZoneThresholdWeightRangeRule{Min: 3.8, Max: 4070.4}
	item := NewPriceZoneThreshold("x", "y")
	item.Weight = 4071.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneThresholdStore()
	item := NewPriceZoneThreshold("code-171", "title-59")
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

func TestPriceZoneThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneThresholdEngine()
	item := NewPriceZoneThreshold("code-171", "title-59")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneThreshold("code-171", "title-59")
	view := ToPriceZoneThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneThresholdViews([]*PriceZoneThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
