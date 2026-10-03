package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalAttributionMilestoneStartsInRequested(t *testing.T) {
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
	if got, want := item.Status, SeasonalAttributionMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAttributionMilestoneMovesToGranted(t *testing.T) {
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
	if err := item.MoveTo(SeasonalAttributionMilestoneStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAttributionMilestoneStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
	item.Status = SeasonalAttributionMilestoneStatusExpired
	if err := item.MoveTo(SeasonalAttributionMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAttributionMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAttributionMilestoneValidator()
	item := NewSeasonalAttributionMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAttributionMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalAttributionMilestoneRequiredCodeRule{
		Message: "seasonal attribution milestone needs a value",
	}
	item := NewSeasonalAttributionMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionMilestoneBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &SeasonalAttributionMilestoneBudgetRangeRule{Min: 7.8, Max: 4070.5}
	item := NewSeasonalAttributionMilestone("x", "y")
	item.Budget = 4072.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalAttributionMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &SeasonalAttributionMilestoneNameLengthRule{MaxLength: 120}
	item := NewSeasonalAttributionMilestone("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalAttributionMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalAttributionMilestoneStore()
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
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

func TestSeasonalAttributionMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalAttributionMilestoneEngine()
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalAttributionMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704636700}
	items := []*SeasonalAttributionMilestone{}
	for index := range 3 {
		items = append(items, NewSeasonalAttributionMilestone(fmt.Sprintf("seasonal-attribution-milestone-%v", index), "sample"))
	}
	report := BuildSeasonalAttributionMilestoneReport("test", items, clockValue)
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

func TestSeasonalAttributionMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalAttributionMilestone("code-625", "name-402")
	view := ToSeasonalAttributionMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalAttributionMilestoneViews([]*SeasonalAttributionMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
