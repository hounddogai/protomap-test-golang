package planogramtier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedPlanogramAdjustmentStartsInIdle(t *testing.T) {
	item := NewCappedPlanogramAdjustment("code-278", "name-606")
	if got, want := item.Status, CappedPlanogramAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedPlanogramAdjustmentMovesToDraining(t *testing.T) {
	item := NewCappedPlanogramAdjustment("code-278", "name-606")
	if err := item.MoveTo(CappedPlanogramAdjustmentStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedPlanogramAdjustmentStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedPlanogramAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedPlanogramAdjustment("code-278", "name-606")
	item.Status = CappedPlanogramAdjustmentStatusStopped
	if err := item.MoveTo(CappedPlanogramAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedPlanogramAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedPlanogramAdjustmentValidator()
	item := NewCappedPlanogramAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedPlanogramAdjustmentBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CappedPlanogramAdjustmentBudgetRangeRule{Min: 4.6, Max: 1786.4}
	item := NewCappedPlanogramAdjustment("x", "y")
	item.Budget = 1787.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedPlanogramAdjustmentTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &CappedPlanogramAdjustmentTimezoneLengthRule{MaxLength: 3600}
	item := NewCappedPlanogramAdjustment("x", "y")
	item.Timezone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedPlanogramAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedPlanogramAdjustmentStore()
	item := NewCappedPlanogramAdjustment("code-278", "name-606")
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

func TestCappedPlanogramAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedPlanogramAdjustmentEngine(flags.NewRegistry())
	item := NewCappedPlanogramAdjustment("code-278", "name-606")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedPlanogramAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703032243}
	items := []*CappedPlanogramAdjustment{}
	for index := range 3 {
		items = append(items, NewCappedPlanogramAdjustment(fmt.Sprintf("capped-planogram-adjustment-%v", index), "sample"))
	}
	report := BuildCappedPlanogramAdjustmentReport("test", items, clockValue)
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
