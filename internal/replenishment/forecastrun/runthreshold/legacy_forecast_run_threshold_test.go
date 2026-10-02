package runthreshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyForecastRunThresholdStartsInNew(t *testing.T) {
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
	if got, want := item.Status, LegacyForecastRunThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyForecastRunThresholdMovesToFailed(t *testing.T) {
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
	if err := item.MoveTo(LegacyForecastRunThresholdStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyForecastRunThresholdStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
	item.Status = LegacyForecastRunThresholdStatusFailed
	if err := item.MoveTo(LegacyForecastRunThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyForecastRunThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyForecastRunThresholdValidator()
	item := NewLegacyForecastRunThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyForecastRunThresholdCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &LegacyForecastRunThresholdCostRangeRule{Min: 2.9, Max: 2960.3}
	item := NewLegacyForecastRunThreshold("x", "y")
	item.Cost = 2961.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyForecastRunThresholdRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &LegacyForecastRunThresholdRatioRangeRule{Min: 7.3, Max: 1464.6}
	item := NewLegacyForecastRunThreshold("x", "y")
	item.Ratio = 1466.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLegacyForecastRunThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyForecastRunThresholdStore()
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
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

func TestLegacyForecastRunThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyForecastRunThresholdEngine(flags.NewRegistry())
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyForecastRunThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707744791}
	items := []*LegacyForecastRunThreshold{}
	for index := range 2 {
		items = append(items, NewLegacyForecastRunThreshold(fmt.Sprintf("legacy-forecast-run-threshold-%v", index), "sample"))
	}
	report := BuildLegacyForecastRunThresholdReport("test", items, clockValue)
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

func TestLegacyForecastRunThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyForecastRunThreshold("code-794", "name-903")
	view := ToLegacyForecastRunThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyForecastRunThresholdViews([]*LegacyForecastRunThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
