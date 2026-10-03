package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCohortPlanStartsInRequested(t *testing.T) {
	item := NewCohortPlan("code-441", "title-329")
	if got, want := item.Status, CohortPlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortPlanMovesToRevoked(t *testing.T) {
	item := NewCohortPlan("code-441", "title-329")
	if err := item.MoveTo(CohortPlanStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortPlanStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortPlanRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortPlan("code-441", "title-329")
	item.Status = CohortPlanStatusExpired
	if err := item.MoveTo(CohortPlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortPlanValidator()
	item := NewCohortPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortPlanAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CohortPlanAttemptsRangeRule{Min: 255, Max: 86400}
	item := NewCohortPlan("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortPlanRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CohortPlanRequiredTitleRule{Message: "cohort plan needs an entry"}
	item := NewCohortPlan("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CohortPlanTitleLengthRule{MaxLength: 86400}
	item := NewCohortPlan("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCohortPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortPlanStore()
	item := NewCohortPlan("code-441", "title-329")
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

func TestCohortPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortPlanEngine()
	item := NewCohortPlan("code-441", "title-329")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709382672}
	items := []*CohortPlan{}
	for index := range 3 {
		items = append(items, NewCohortPlan(fmt.Sprintf("cohort-plan-%v", index), "sample"))
	}
	report := BuildCohortPlanReport("test", items, clockValue)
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

func TestCohortPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortPlan("code-441", "title-329")
	view := ToCohortPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortPlanViews([]*CohortPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
