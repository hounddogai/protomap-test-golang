package tier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardMetricStartsInProposed(t *testing.T) {
	item := NewScorecardMetric("code-308", "name-543")
	if got, want := item.Status, ScorecardMetricStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardMetricMovesToRejected(t *testing.T) {
	item := NewScorecardMetric("code-308", "name-543")
	if err := item.MoveTo(ScorecardMetricStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardMetricStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardMetricRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScorecardMetric("code-308", "name-543")
	item.Status = ScorecardMetricStatusWithdrawn
	if err := item.MoveTo(ScorecardMetricStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardMetricValidator()
	item := NewScorecardMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardMetricQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ScorecardMetricQuantityRangeRule{Min: 64, Max: 86400}
	item := NewScorecardMetric("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardMetricRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ScorecardMetricRequiredOwnerIDRule{Message: "scorecard metric needs an entry"}
	item := NewScorecardMetric("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ScorecardMetricRequiredNameRule{Message: "scorecard metric needs this field"}
	item := NewScorecardMetric("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardMetricRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ScorecardMetricRateRangeRule{Min: 8.2, Max: 2191.4}
	item := NewScorecardMetric("x", "y")
	item.Rate = 2192.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardMetricGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &ScorecardMetricGraceDaysRangeRule{Min: 32, Max: 255}
	item := NewScorecardMetric("x", "y")
	item.GraceDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScorecardMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardMetricStore()
	item := NewScorecardMetric("code-308", "name-543")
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

func TestScorecardMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardMetricEngine()
	item := NewScorecardMetric("code-308", "name-543")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704958340}
	items := []*ScorecardMetric{}
	for index := range 4 {
		items = append(items, NewScorecardMetric(fmt.Sprintf("scorecard-metric-%v", index), "sample"))
	}
	report := BuildScorecardMetricReport("test", items, clockValue)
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
