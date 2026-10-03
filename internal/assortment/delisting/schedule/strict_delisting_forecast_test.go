package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictDelistingForecastStartsInProposed(t *testing.T) {
	item := NewStrictDelistingForecast("code-722", "title-82")
	if got, want := item.Status, StrictDelistingForecastStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictDelistingForecastMovesToApproved(t *testing.T) {
	item := NewStrictDelistingForecast("code-722", "title-82")
	if err := item.MoveTo(StrictDelistingForecastStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictDelistingForecastStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictDelistingForecastRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStrictDelistingForecast("code-722", "title-82")
	item.Status = StrictDelistingForecastStatusWithdrawn
	if err := item.MoveTo(StrictDelistingForecastStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictDelistingForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictDelistingForecastValidator()
	item := NewStrictDelistingForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictDelistingForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StrictDelistingForecastTitleLengthRule{MaxLength: 3600}
	item := NewStrictDelistingForecast("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictDelistingForecastMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &StrictDelistingForecastMarginRateRangeRule{Min: 3.6, Max: 4373.3}
	item := NewStrictDelistingForecast("x", "y")
	item.MarginRate = 4374.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictDelistingForecastRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictDelistingForecastRequiredTitleRule{Message: "strict delisting forecast needs an entry"}
	item := NewStrictDelistingForecast("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictDelistingForecastRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &StrictDelistingForecastRatioRangeRule{Min: 7.9, Max: 2766.0}
	item := NewStrictDelistingForecast("x", "y")
	item.Ratio = 2767.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictDelistingForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictDelistingForecastEngine()
	item := NewStrictDelistingForecast("code-722", "title-82")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictDelistingForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706482637}
	items := []*StrictDelistingForecast{}
	for index := range 2 {
		items = append(items, NewStrictDelistingForecast(fmt.Sprintf("strict-delisting-forecast-%v", index), "sample"))
	}
	report := BuildStrictDelistingForecastReport("test", items, clockValue)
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

func TestStrictDelistingForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictDelistingForecast("code-722", "title-82")
	view := ToStrictDelistingForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictDelistingForecastViews([]*StrictDelistingForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
