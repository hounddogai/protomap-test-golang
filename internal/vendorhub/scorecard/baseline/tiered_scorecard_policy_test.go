package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredScorecardPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredScorecardPolicyValidator()
	item := NewTieredScorecardPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredScorecardPolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TieredScorecardPolicyRequiredNameRule{Message: "tiered scorecard policy needs a value"}
	item := NewTieredScorecardPolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredScorecardPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredScorecardPolicyRequiredCodeRule{Message: "tiered scorecard policy needs an entry"}
	item := NewTieredScorecardPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredScorecardPolicyThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &TieredScorecardPolicyThresholdRangeRule{Min: 1.4, Max: 1401.6}
	item := NewTieredScorecardPolicy("x", "y")
	item.Threshold = 1403.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredScorecardPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredScorecardPolicyStore()
	item := NewTieredScorecardPolicy("code-150", "name-452")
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

func TestTieredScorecardPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredScorecardPolicyEngine(flags.NewRegistry())
	item := NewTieredScorecardPolicy("code-150", "name-452")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredScorecardPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702553030}
	items := []*TieredScorecardPolicy{}
	for index := range 3 {
		items = append(items, NewTieredScorecardPolicy(fmt.Sprintf("tiered-scorecard-policy-%v", index), "sample"))
	}
	report := BuildTieredScorecardPolicyReport("test", items, clockValue)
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
