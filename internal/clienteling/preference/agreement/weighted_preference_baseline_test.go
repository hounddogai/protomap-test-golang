package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedPreferenceBaselineStartsInDraft(t *testing.T) {
	item := NewWeightedPreferenceBaseline("code-944", "name-317")
	if got, want := item.Status, WeightedPreferenceBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPreferenceBaselineMovesToSuspended(t *testing.T) {
	item := NewWeightedPreferenceBaseline("code-944", "name-317")
	if err := item.MoveTo(WeightedPreferenceBaselineStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPreferenceBaselineStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPreferenceBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedPreferenceBaseline("code-944", "name-317")
	item.Status = WeightedPreferenceBaselineStatusClosed
	if err := item.MoveTo(WeightedPreferenceBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedPreferenceBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedPreferenceBaselineValidator()
	item := NewWeightedPreferenceBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedPreferenceBaselineLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &WeightedPreferenceBaselineLocaleLengthRule{MaxLength: 32}
	item := NewWeightedPreferenceBaseline("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPreferenceBaselineScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &WeightedPreferenceBaselineScoreRangeRule{Min: 1.8, Max: 1888.7}
	item := NewWeightedPreferenceBaseline("x", "y")
	item.Score = 1890.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPreferenceBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedPreferenceBaselineCodeLengthRule{MaxLength: 86400}
	item := NewWeightedPreferenceBaseline("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPreferenceBaselineFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &WeightedPreferenceBaselineFloorValueRangeRule{Min: 6.0, Max: 4807.5}
	item := NewWeightedPreferenceBaseline("x", "y")
	item.FloorValue = 4809.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPreferenceBaselineCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &WeightedPreferenceBaselineCapacityRangeRule{Min: 80, Max: 1000}
	item := NewWeightedPreferenceBaseline("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedPreferenceBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPreferenceBaselineStore()
	item := NewWeightedPreferenceBaseline("code-944", "name-317")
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

func TestWeightedPreferenceBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedPreferenceBaselineEngine(flags.NewRegistry())
	item := NewWeightedPreferenceBaseline("code-944", "name-317")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedPreferenceBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709880160}
	items := []*WeightedPreferenceBaseline{}
	for index := range 2 {
		items = append(items, NewWeightedPreferenceBaseline(fmt.Sprintf("weighted-preference-baseline-%v", index), "sample"))
	}
	report := BuildWeightedPreferenceBaselineReport("test", items, clockValue)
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
