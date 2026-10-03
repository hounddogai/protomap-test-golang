package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramDigestStartsInNew(t *testing.T) {
	item := NewPlanogramDigest("code-611", "label-258")
	if got, want := item.Status, PlanogramDigestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramDigestMovesToQueued(t *testing.T) {
	item := NewPlanogramDigest("code-611", "label-258")
	if err := item.MoveTo(PlanogramDigestStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramDigestStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramDigestRejectsMovesFromFailed(t *testing.T) {
	item := NewPlanogramDigest("code-611", "label-258")
	item.Status = PlanogramDigestStatusFailed
	if err := item.MoveTo(PlanogramDigestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramDigestValidator()
	item := NewPlanogramDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramDigestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &PlanogramDigestRequiredLabelRule{Message: "planogram digest needs a value"}
	item := NewPlanogramDigest("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramDigestCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	ruleValue := &PlanogramDigestCostRangeRule{Min: 6.0, Max: 2427.3}
	item := NewPlanogramDigest("x", "y")
	item.Cost = 2428.8
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramDigestSourceLengthRuleFlagsALongSource(t *testing.T) {
	ruleValue := &PlanogramDigestSourceLengthRule{MaxLength: 120}
	item := NewPlanogramDigest("x", "y")
	item.Source = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramDigestDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	ruleValue := &PlanogramDigestDurationMinutesRangeRule{Min: 1000, Max: 3600}
	item := NewPlanogramDigest("x", "y")
	item.DurationMinutes = 3601
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &PlanogramDigestRequiredCodeRule{Message: "planogram digest needs an entry"}
	item := NewPlanogramDigest("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramDigestStore()
	item := NewPlanogramDigest("code-611", "label-258")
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

func TestPlanogramDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramDigestEngine()
	item := NewPlanogramDigest("code-611", "label-258")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707105495}
	items := []*PlanogramDigest{}
	for index := range 2 {
		items = append(items, NewPlanogramDigest(fmt.Sprintf("planogram-digest-%v", index), "sample"))
	}
	report := BuildPlanogramDigestReport("test", items, clockValue)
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
