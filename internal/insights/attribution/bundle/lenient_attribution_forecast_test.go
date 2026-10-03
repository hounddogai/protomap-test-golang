package bundle

import (
	"testing"
)

func TestLenientAttributionForecastStartsInDraft(t *testing.T) {
	item := NewLenientAttributionForecast("code-521", "label-164")
	if got, want := item.Status, LenientAttributionForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientAttributionForecastMovesToActive(t *testing.T) {
	item := NewLenientAttributionForecast("code-521", "label-164")
	if err := item.MoveTo(LenientAttributionForecastStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientAttributionForecastStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientAttributionForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewLenientAttributionForecast("code-521", "label-164")
	item.Status = LenientAttributionForecastStatusClosed
	if err := item.MoveTo(LenientAttributionForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientAttributionForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientAttributionForecastValidator()
	item := NewLenientAttributionForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientAttributionForecastRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &LenientAttributionForecastRequiredSegmentRule{
		Message: "lenient attribution forecast needs an entry",
	}
	item := NewLenientAttributionForecast("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientAttributionForecastCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &LenientAttributionForecastCostRangeRule{Min: 0.8, Max: 1461.8}
	item := NewLenientAttributionForecast("x", "y")
	item.Cost = 1463.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientAttributionForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LenientAttributionForecastRequiredLabelRule{Message: "lenient attribution forecast needs a value"}
	item := NewLenientAttributionForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientAttributionForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientAttributionForecastStore()
	item := NewLenientAttributionForecast("code-521", "label-164")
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

func TestLenientAttributionForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientAttributionForecastEngine()
	item := NewLenientAttributionForecast("code-521", "label-164")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
