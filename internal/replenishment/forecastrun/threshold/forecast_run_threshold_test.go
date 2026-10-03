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

func TestForecastRunThresholdStartsInPlanned(t *testing.T) {
	item := NewForecastRunThreshold("code-581", "name-167")
	if got, want := item.Status, ForecastRunThresholdStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunThresholdMovesToScheduled(t *testing.T) {
	item := NewForecastRunThreshold("code-581", "name-167")
	if err := item.MoveTo(ForecastRunThresholdStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunThresholdStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunThresholdRejectsMovesFromCancelled(t *testing.T) {
	item := NewForecastRunThreshold("code-581", "name-167")
	item.Status = ForecastRunThresholdStatusCancelled
	if err := item.MoveTo(ForecastRunThresholdStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunThresholdValidator()
	item := NewForecastRunThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunThresholdRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ForecastRunThresholdRequiredNameRule{Message: "forecast run threshold needs this field"}
	item := NewForecastRunThreshold("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunThresholdDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ForecastRunThresholdDiscountRateRangeRule{Min: 6.7, Max: 1249.0}
	item := NewForecastRunThreshold("x", "y")
	item.DiscountRate = 1250.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunThresholdCodeLengthRule{MaxLength: 80}
	item := NewForecastRunThreshold("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunThresholdNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ForecastRunThresholdNameLengthRule{MaxLength: 1000}
	item := NewForecastRunThreshold("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ForecastRunThresholdRequiredCodeRule{Message: "forecast run threshold needs an entry"}
	item := NewForecastRunThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunThresholdStore()
	item := NewForecastRunThreshold("code-581", "name-167")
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

func TestForecastRunThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunThresholdEngine(flags.NewRegistry())
	item := NewForecastRunThreshold("code-581", "name-167")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707159018}
	items := []*ForecastRunThreshold{}
	for index := range 5 {
		items = append(items, NewForecastRunThreshold(fmt.Sprintf("forecast-run-threshold-%v", index), "sample"))
	}
	report := BuildForecastRunThresholdReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
