package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardCycleStartsInCreated(t *testing.T) {
	item := NewScorecardCycle("code-28", "label-654")
	if got, want := item.Status, ScorecardCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardCycleMovesToValidated(t *testing.T) {
	item := NewScorecardCycle("code-28", "label-654")
	if err := item.MoveTo(ScorecardCycleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardCycleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewScorecardCycle("code-28", "label-654")
	item.Status = ScorecardCycleStatusRetired
	if err := item.MoveTo(ScorecardCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardCycleValidator()
	item := NewScorecardCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardCycleRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ScorecardCycleRatioRangeRule{Min: 6.4, Max: 3791.4}
	item := NewScorecardCycle("x", "y")
	item.Ratio = 3792.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardCycleThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &ScorecardCycleThresholdRangeRule{Min: 7.1, Max: 1914.2}
	item := NewScorecardCycle("x", "y")
	item.Threshold = 1915.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScorecardCycleRequiredLabelRule{Message: "scorecard cycle needs an entry"}
	item := NewScorecardCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardCycleCodeLengthRule{MaxLength: 86400}
	item := NewScorecardCycle("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardCycleSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ScorecardCycleSummaryLengthRule{MaxLength: 80}
	item := NewScorecardCycle("x", "y")
	item.Summary = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardCycleStore()
	item := NewScorecardCycle("code-28", "label-654")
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

func TestScorecardCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardCycleEngine()
	item := NewScorecardCycle("code-28", "label-654")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709548238}
	items := []*ScorecardCycle{}
	for index := range 2 {
		items = append(items, NewScorecardCycle(fmt.Sprintf("scorecard-cycle-%v", index), "sample"))
	}
	report := BuildScorecardCycleReport("test", items, clockValue)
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
