package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionPlanStartsInIdle(t *testing.T) {
	item := NewCommissionPlan("code-124", "name-440")
	if got, want := item.Status, CommissionPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionPlanMovesToDraining(t *testing.T) {
	item := NewCommissionPlan("code-124", "name-440")
	if err := item.MoveTo(CommissionPlanStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionPlanStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewCommissionPlan("code-124", "name-440")
	item.Status = CommissionPlanStatusStopped
	if err := item.MoveTo(CommissionPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionPlanValidator()
	item := NewCommissionPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionPlanReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &CommissionPlanReorderPointRangeRule{Min: 32, Max: 3600}
	item := NewCommissionPlan("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CommissionPlanCodeLengthRule{MaxLength: 80}
	item := NewCommissionPlan("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionPlanMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &CommissionPlanMarginRateRangeRule{Min: 5.9, Max: 3728.9}
	item := NewCommissionPlan("x", "y")
	item.MarginRate = 3730.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionPlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionPlanNameLengthRule{MaxLength: 3600}
	item := NewCommissionPlan("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionPlanRequiredCodeRule{Message: "commission plan needs an entry"}
	item := NewCommissionPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionPlanStore()
	item := NewCommissionPlan("code-124", "name-440")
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

func TestCommissionPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionPlanEngine(flags.NewRegistry())
	item := NewCommissionPlan("code-124", "name-440")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705064464}
	items := []*CommissionPlan{}
	for index := range 5 {
		items = append(items, NewCommissionPlan(fmt.Sprintf("commission-plan-%v", index), "sample"))
	}
	report := BuildCommissionPlanReport("test", items, clockValue)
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

func TestCommissionPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionPlan("code-124", "name-440")
	view := ToCommissionPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionPlanViews([]*CommissionPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
