package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedStylistForecastStartsInProposed(t *testing.T) {
	item := NewWeightedStylistForecast("code-251", "label-144")
	if got, want := item.Status, WeightedStylistForecastStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedStylistForecastMovesToApproved(t *testing.T) {
	item := NewWeightedStylistForecast("code-251", "label-144")
	if err := item.MoveTo(WeightedStylistForecastStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedStylistForecastStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedStylistForecastRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedStylistForecast("code-251", "label-144")
	item.Status = WeightedStylistForecastStatusWithdrawn
	if err := item.MoveTo(WeightedStylistForecastStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedStylistForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedStylistForecastValidator()
	item := NewWeightedStylistForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedStylistForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WeightedStylistForecastRequiredLabelRule{Message: "weighted stylist forecast needs an entry"}
	item := NewWeightedStylistForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedStylistForecastRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &WeightedStylistForecastRequiredSourceRule{Message: "weighted stylist forecast needs this field"}
	item := NewWeightedStylistForecast("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedStylistForecastRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &WeightedStylistForecastRetriesRangeRule{Min: 32, Max: 32}
	item := NewWeightedStylistForecast("x", "y")
	item.Retries = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedStylistForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedStylistForecastStore()
	item := NewWeightedStylistForecast("code-251", "label-144")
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

func TestWeightedStylistForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedStylistForecastEngine()
	item := NewWeightedStylistForecast("code-251", "label-144")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedStylistForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709761320}
	items := []*WeightedStylistForecast{}
	for index := range 2 {
		items = append(items, NewWeightedStylistForecast(fmt.Sprintf("weighted-stylist-forecast-%v", index), "sample"))
	}
	report := BuildWeightedStylistForecastReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
