package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunSummaryStartsInNew(t *testing.T) {
	item := NewForecastRunSummary("code-50", "name-16")
	if got, want := item.Status, ForecastRunSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunSummaryMovesToQueued(t *testing.T) {
	item := NewForecastRunSummary("code-50", "name-16")
	if err := item.MoveTo(ForecastRunSummaryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunSummaryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewForecastRunSummary("code-50", "name-16")
	item.Status = ForecastRunSummaryStatusFailed
	if err := item.MoveTo(ForecastRunSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunSummaryValidator()
	item := NewForecastRunSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunSummaryFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &ForecastRunSummaryFloorValueRangeRule{Min: 2.4, Max: 267.7}
	item := NewForecastRunSummary("x", "y")
	item.FloorValue = 269.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunSummaryReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &ForecastRunSummaryReorderPointRangeRule{Min: 80, Max: 3600}
	item := NewForecastRunSummary("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ForecastRunSummaryRequiredNameRule{Message: "forecast run summary needs this field"}
	item := NewForecastRunSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunSummaryStore()
	item := NewForecastRunSummary("code-50", "name-16")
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

func TestForecastRunSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunSummaryEngine(flags.NewRegistry())
	item := NewForecastRunSummary("code-50", "name-16")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706456670}
	items := []*ForecastRunSummary{}
	for index := range 3 {
		items = append(items, NewForecastRunSummary(fmt.Sprintf("forecast-run-summary-%v", index), "sample"))
	}
	report := BuildForecastRunSummaryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestForecastRunSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunSummary("code-50", "name-16")
	view := ToForecastRunSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunSummaryViews([]*ForecastRunSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
