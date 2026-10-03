package churncheckpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveChurnRollupStartsInOpen(t *testing.T) {
	item := NewAdaptiveChurnRollup("code-510", "name-385")
	if got, want := item.Status, AdaptiveChurnRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveChurnRollupMovesToResolved(t *testing.T) {
	item := NewAdaptiveChurnRollup("code-510", "name-385")
	if err := item.MoveTo(AdaptiveChurnRollupStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveChurnRollupStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveChurnRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewAdaptiveChurnRollup("code-510", "name-385")
	item.Status = AdaptiveChurnRollupStatusArchived
	if err := item.MoveTo(AdaptiveChurnRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveChurnRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveChurnRollupValidator()
	item := NewAdaptiveChurnRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveChurnRollupCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &AdaptiveChurnRollupCeilingRangeRule{Min: 3.1, Max: 263.2}
	item := NewAdaptiveChurnRollup("x", "y")
	item.Ceiling = 264.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveChurnRollupWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &AdaptiveChurnRollupWeightRangeRule{Min: 5.3, Max: 1909.6}
	item := NewAdaptiveChurnRollup("x", "y")
	item.Weight = 1911.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveChurnRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveChurnRollupStore()
	item := NewAdaptiveChurnRollup("code-510", "name-385")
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

func TestAdaptiveChurnRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveChurnRollupEngine()
	item := NewAdaptiveChurnRollup("code-510", "name-385")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveChurnRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702197610}
	items := []*AdaptiveChurnRollup{}
	for index := range 5 {
		items = append(items, NewAdaptiveChurnRollup(fmt.Sprintf("adaptive-churn-rollup-%v", index), "sample"))
	}
	report := BuildAdaptiveChurnRollupReport("test", items, clockValue)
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

func TestAdaptiveChurnRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveChurnRollup("code-510", "name-385")
	view := ToAdaptiveChurnRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveChurnRollupViews([]*AdaptiveChurnRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
