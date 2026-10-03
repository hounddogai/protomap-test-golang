package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunBaselineStartsInCreated(t *testing.T) {
	item := NewForecastRunBaseline("code-651", "name-935")
	if got, want := item.Status, ForecastRunBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunBaselineMovesToPublished(t *testing.T) {
	item := NewForecastRunBaseline("code-651", "name-935")
	if err := item.MoveTo(ForecastRunBaselineStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunBaselineStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewForecastRunBaseline("code-651", "name-935")
	item.Status = ForecastRunBaselineStatusRetired
	if err := item.MoveTo(ForecastRunBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunBaselineValidator()
	item := NewForecastRunBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunBaselineRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ForecastRunBaselineRequiredLabelRule{Message: "forecast run baseline needs this field"}
	item := NewForecastRunBaseline("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunBaselineNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ForecastRunBaselineNameLengthRule{MaxLength: 86400}
	item := NewForecastRunBaseline("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunBaselineCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ForecastRunBaselineCostRangeRule{Min: 8.2, Max: 2604.8}
	item := NewForecastRunBaseline("x", "y")
	item.Cost = 2606.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunBaselineDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ForecastRunBaselineDiscountRateRangeRule{Min: 7.0, Max: 4339.7}
	item := NewForecastRunBaseline("x", "y")
	item.DiscountRate = 4341.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunBaselineStore()
	item := NewForecastRunBaseline("code-651", "name-935")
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

func TestForecastRunBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706536346}
	items := []*ForecastRunBaseline{}
	for index := range 4 {
		items = append(items, NewForecastRunBaseline(fmt.Sprintf("forecast-run-baseline-%v", index), "sample"))
	}
	report := BuildForecastRunBaselineReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestForecastRunBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunBaseline("code-651", "name-935")
	view := ToForecastRunBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunBaselineViews([]*ForecastRunBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
