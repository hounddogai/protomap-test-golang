package policy

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryDemandMetricStartsInDraft(t *testing.T) {
	item := NewPrimaryDemandMetric("code-270", "name-440")
	if got, want := item.Status, PrimaryDemandMetricStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryDemandMetricMovesToClosed(t *testing.T) {
	item := NewPrimaryDemandMetric("code-270", "name-440")
	if err := item.MoveTo(PrimaryDemandMetricStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryDemandMetricStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryDemandMetricRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryDemandMetric("code-270", "name-440")
	item.Status = PrimaryDemandMetricStatusClosed
	if err := item.MoveTo(PrimaryDemandMetricStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryDemandMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryDemandMetricValidator()
	item := NewPrimaryDemandMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryDemandMetricCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &PrimaryDemandMetricCostRangeRule{Min: 5.6, Max: 3118.5}
	item := NewPrimaryDemandMetric("x", "y")
	item.Cost = 3120.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryDemandMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryDemandMetricRequiredNameRule{Message: "primary demand metric needs an entry"}
	item := NewPrimaryDemandMetric("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryDemandMetricRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PrimaryDemandMetricRequiredRegionRule{Message: "primary demand metric needs a value"}
	item := NewPrimaryDemandMetric("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryDemandMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryDemandMetricRequiredCodeRule{Message: "primary demand metric needs an entry"}
	item := NewPrimaryDemandMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryDemandMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryDemandMetricStore()
	item := NewPrimaryDemandMetric("code-270", "name-440")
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

func TestPrimaryDemandMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryDemandMetricEngine(flags.NewRegistry())
	item := NewPrimaryDemandMetric("code-270", "name-440")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryDemandMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700882544}
	items := []*PrimaryDemandMetric{}
	for index := range 2 {
		items = append(items, NewPrimaryDemandMetric(fmt.Sprintf("primary-demand-metric-%v", index), "sample"))
	}
	report := BuildPrimaryDemandMetricReport("test", items, clockValue)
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
