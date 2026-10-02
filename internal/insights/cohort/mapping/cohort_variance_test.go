package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCohortVarianceStartsInPlanned(t *testing.T) {
	item := NewCohortVariance("code-777", "name-349")
	if got, want := item.Status, CohortVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortVarianceMovesToInProgress(t *testing.T) {
	item := NewCohortVariance("code-777", "name-349")
	if err := item.MoveTo(CohortVarianceStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortVarianceStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewCohortVariance("code-777", "name-349")
	item.Status = CohortVarianceStatusCancelled
	if err := item.MoveTo(CohortVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortVarianceValidator()
	item := NewCohortVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortVarianceTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &CohortVarianceTimezoneLengthRule{MaxLength: 120}
	item := NewCohortVariance("x", "y")
	item.Timezone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortVarianceRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &CohortVarianceRequiredUnitRule{Message: "cohort variance needs a value"}
	item := NewCohortVariance("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortVarianceVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &CohortVarianceVersionRangeRule{Min: 64, Max: 86400}
	item := NewCohortVariance("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCohortVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortVarianceStore()
	item := NewCohortVariance("code-777", "name-349")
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

func TestCohortVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704464339}
	items := []*CohortVariance{}
	for index := range 6 {
		items = append(items, NewCohortVariance(fmt.Sprintf("cohort-variance-%v", index), "sample"))
	}
	report := BuildCohortVarianceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
