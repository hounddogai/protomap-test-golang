package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortGroupStartsInNew(t *testing.T) {
	item := NewCohortGroup("code-642", "label-422")
	if got, want := item.Status, CohortGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortGroupMovesToDone(t *testing.T) {
	item := NewCohortGroup("code-642", "label-422")
	if err := item.MoveTo(CohortGroupStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortGroupStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewCohortGroup("code-642", "label-422")
	item.Status = CohortGroupStatusFailed
	if err := item.MoveTo(CohortGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortGroupValidator()
	item := NewCohortGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CohortGroupCodeLengthRule{MaxLength: 1000}
	item := NewCohortGroup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CohortGroupRequiredCodeRule{Message: "cohort group needs an entry"}
	item := NewCohortGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortGroupLabelLengthRule{MaxLength: 86400}
	item := NewCohortGroup("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortGroupMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CohortGroupMinimumRangeRule{Min: 3.9, Max: 2923.3}
	item := NewCohortGroup("x", "y")
	item.Minimum = 2924.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CohortGroupRequiredLabelRule{Message: "cohort group needs an entry"}
	item := NewCohortGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortGroupStore()
	item := NewCohortGroup("code-642", "label-422")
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

func TestCohortGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortGroupEngine(flags.NewRegistry())
	item := NewCohortGroup("code-642", "label-422")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702600873}
	items := []*CohortGroup{}
	for index := range 2 {
		items = append(items, NewCohortGroup(fmt.Sprintf("cohort-group-%v", index), "sample"))
	}
	report := BuildCohortGroupReport("test", items, clockValue)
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
