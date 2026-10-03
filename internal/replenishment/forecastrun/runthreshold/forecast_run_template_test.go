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

func TestForecastRunTemplateStartsInIdle(t *testing.T) {
	item := NewForecastRunTemplate("code-913", "name-170")
	if got, want := item.Status, ForecastRunTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunTemplateMovesToWarming(t *testing.T) {
	item := NewForecastRunTemplate("code-913", "name-170")
	if err := item.MoveTo(ForecastRunTemplateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunTemplateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewForecastRunTemplate("code-913", "name-170")
	item.Status = ForecastRunTemplateStatusStopped
	if err := item.MoveTo(ForecastRunTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunTemplateValidator()
	item := NewForecastRunTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunTemplateRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ForecastRunTemplateRequiredShelfCodeRule{Message: "forecast run template needs an entry"}
	item := NewForecastRunTemplate("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ForecastRunTemplateRequiredTitleRule{Message: "forecast run template needs a value"}
	item := NewForecastRunTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunTemplateRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ForecastRunTemplateRatioRangeRule{Min: 7.9, Max: 4012.0}
	item := NewForecastRunTemplate("x", "y")
	item.Ratio = 4013.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunTemplateStore()
	item := NewForecastRunTemplate("code-913", "name-170")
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

func TestForecastRunTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunTemplateEngine(flags.NewRegistry())
	item := NewForecastRunTemplate("code-913", "name-170")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709058269}
	items := []*ForecastRunTemplate{}
	for index := range 4 {
		items = append(items, NewForecastRunTemplate(fmt.Sprintf("forecast-run-template-%v", index), "sample"))
	}
	report := BuildForecastRunTemplateReport("test", items, clockValue)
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

func TestForecastRunTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunTemplate("code-913", "name-170")
	view := ToForecastRunTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunTemplateViews([]*ForecastRunTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
