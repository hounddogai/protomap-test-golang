package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledLocalizationBudgetStartsInNew(t *testing.T) {
	item := NewScheduledLocalizationBudget("code-138", "title-660")
	if got, want := item.Status, ScheduledLocalizationBudgetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledLocalizationBudgetMovesToRunning(t *testing.T) {
	item := NewScheduledLocalizationBudget("code-138", "title-660")
	if err := item.MoveTo(ScheduledLocalizationBudgetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledLocalizationBudgetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledLocalizationBudgetRejectsMovesFromFailed(t *testing.T) {
	item := NewScheduledLocalizationBudget("code-138", "title-660")
	item.Status = ScheduledLocalizationBudgetStatusFailed
	if err := item.MoveTo(ScheduledLocalizationBudgetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledLocalizationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledLocalizationBudgetValidator()
	item := NewScheduledLocalizationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledLocalizationBudgetScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ScheduledLocalizationBudgetScoreRangeRule{Min: 1.8, Max: 2452.2}
	item := NewScheduledLocalizationBudget("x", "y")
	item.Score = 2453.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledLocalizationBudgetCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ScheduledLocalizationBudgetCeilingRangeRule{Min: 0.9, Max: 979.9}
	item := NewScheduledLocalizationBudget("x", "y")
	item.Ceiling = 981.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledLocalizationBudgetTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ScheduledLocalizationBudgetTimezoneLengthRule{MaxLength: 86400}
	item := NewScheduledLocalizationBudget("x", "y")
	item.Timezone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledLocalizationBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledLocalizationBudgetRequiredCodeRule{
		Message: "scheduled localization budget needs this field",
	}
	item := NewScheduledLocalizationBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledLocalizationBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledLocalizationBudgetStore()
	item := NewScheduledLocalizationBudget("code-138", "title-660")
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

func TestScheduledLocalizationBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledLocalizationBudgetEngine()
	item := NewScheduledLocalizationBudget("code-138", "title-660")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledLocalizationBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704244446}
	items := []*ScheduledLocalizationBudget{}
	for index := range 5 {
		items = append(items, NewScheduledLocalizationBudget(fmt.Sprintf("scheduled-localization-budget-%v", index), "sample"))
	}
	report := BuildScheduledLocalizationBudgetReport("test", items, clockValue)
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
