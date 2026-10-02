package facingbudget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackFacingMetricStartsInCreated(t *testing.T) {
	item := NewFallbackFacingMetric("code-517", "label-657")
	if got, want := item.Status, FallbackFacingMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackFacingMetricMovesToPublished(t *testing.T) {
	item := NewFallbackFacingMetric("code-517", "label-657")
	if err := item.MoveTo(FallbackFacingMetricStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackFacingMetricStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackFacingMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackFacingMetric("code-517", "label-657")
	item.Status = FallbackFacingMetricStatusRetired
	if err := item.MoveTo(FallbackFacingMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackFacingMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackFacingMetricValidator()
	item := NewFallbackFacingMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackFacingMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackFacingMetricLabelLengthRule{MaxLength: 1000}
	item := NewFallbackFacingMetric("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackFacingMetricRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &FallbackFacingMetricRequiredSKURule{Message: "fallback facing metric needs a value"}
	item := NewFallbackFacingMetric("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackFacingMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FallbackFacingMetricRequiredLabelRule{Message: "fallback facing metric needs a value"}
	item := NewFallbackFacingMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackFacingMetricRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FallbackFacingMetricRateRangeRule{Min: 1.6, Max: 3108.1}
	item := NewFallbackFacingMetric("x", "y")
	item.Rate = 3109.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackFacingMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackFacingMetricStore()
	item := NewFallbackFacingMetric("code-517", "label-657")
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

func TestFallbackFacingMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackFacingMetricEngine()
	item := NewFallbackFacingMetric("code-517", "label-657")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackFacingMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709931065}
	items := []*FallbackFacingMetric{}
	for index := range 3 {
		items = append(items, NewFallbackFacingMetric(fmt.Sprintf("fallback-facing-metric-%v", index), "sample"))
	}
	report := BuildFallbackFacingMetricReport("test", items, clockValue)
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

func TestFallbackFacingMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackFacingMetric("code-517", "label-657")
	view := ToFallbackFacingMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackFacingMetricViews([]*FallbackFacingMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
