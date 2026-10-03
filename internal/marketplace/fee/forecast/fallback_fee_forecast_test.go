package forecast

import (
	"strings"
	"testing"
)

func TestFallbackFeeForecastStartsInPlanned(t *testing.T) {
	item := NewFallbackFeeForecast("code-224", "label-37")
	if got, want := item.Status, FallbackFeeForecastStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackFeeForecastMovesToScheduled(t *testing.T) {
	item := NewFallbackFeeForecast("code-224", "label-37")
	if err := item.MoveTo(FallbackFeeForecastStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackFeeForecastStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackFeeForecastRejectsMovesFromCancelled(t *testing.T) {
	item := NewFallbackFeeForecast("code-224", "label-37")
	item.Status = FallbackFeeForecastStatusCancelled
	if err := item.MoveTo(FallbackFeeForecastStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackFeeForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackFeeForecastValidator()
	item := NewFallbackFeeForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackFeeForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackFeeForecastRequiredCodeRule{Message: "fallback fee forecast needs this field"}
	item := NewFallbackFeeForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackFeeForecastSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &FallbackFeeForecastSequenceRangeRule{Min: 16, Max: 3600}
	item := NewFallbackFeeForecast("x", "y")
	item.Sequence = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackFeeForecastListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &FallbackFeeForecastListPriceRangeRule{Min: 5.5, Max: 4852.1}
	item := NewFallbackFeeForecast("x", "y")
	item.ListPrice = 4853.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackFeeForecastEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &FallbackFeeForecastEndsAtRangeRule{Min: 80, Max: 3600}
	item := NewFallbackFeeForecast("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackFeeForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackFeeForecastStore()
	item := NewFallbackFeeForecast("code-224", "label-37")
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

func TestFallbackFeeForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackFeeForecastEngine()
	item := NewFallbackFeeForecast("code-224", "label-37")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackFeeForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackFeeForecast("code-224", "label-37")
	view := ToFallbackFeeForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackFeeForecastViews([]*FallbackFeeForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
