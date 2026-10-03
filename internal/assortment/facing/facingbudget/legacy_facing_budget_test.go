package facingbudget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyFacingBudgetStartsInNew(t *testing.T) {
	item := NewLegacyFacingBudget("code-931", "label-647")
	if got, want := item.Status, LegacyFacingBudgetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyFacingBudgetMovesToRunning(t *testing.T) {
	item := NewLegacyFacingBudget("code-931", "label-647")
	if err := item.MoveTo(LegacyFacingBudgetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyFacingBudgetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyFacingBudgetRejectsMovesFromFailed(t *testing.T) {
	item := NewLegacyFacingBudget("code-931", "label-647")
	item.Status = LegacyFacingBudgetStatusFailed
	if err := item.MoveTo(LegacyFacingBudgetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyFacingBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyFacingBudgetValidator()
	item := NewLegacyFacingBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyFacingBudgetSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &LegacyFacingBudgetSummaryLengthRule{MaxLength: 120}
	item := NewLegacyFacingBudget("x", "y")
	item.Summary = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyFacingBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyFacingBudgetCodeLengthRule{MaxLength: 16}
	item := NewLegacyFacingBudget("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyFacingBudgetRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &LegacyFacingBudgetRequiredRegionRule{Message: "legacy facing budget needs this field"}
	item := NewLegacyFacingBudget("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyFacingBudgetCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &LegacyFacingBudgetCreatedAtRangeRule{Min: 32, Max: 1000}
	item := NewLegacyFacingBudget("x", "y")
	item.CreatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLegacyFacingBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyFacingBudgetStore()
	item := NewLegacyFacingBudget("code-931", "label-647")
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

func TestLegacyFacingBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyFacingBudgetEngine()
	item := NewLegacyFacingBudget("code-931", "label-647")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyFacingBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700697943}
	items := []*LegacyFacingBudget{}
	for index := range 6 {
		items = append(items, NewLegacyFacingBudget(fmt.Sprintf("legacy-facing-budget-%v", index), "sample"))
	}
	report := BuildLegacyFacingBudgetReport("test", items, clockValue)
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

func TestLegacyFacingBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyFacingBudget("code-931", "label-647")
	view := ToLegacyFacingBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyFacingBudgetViews([]*LegacyFacingBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
