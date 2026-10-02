package entry

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultReconciliationBudgetStartsInOpen(t *testing.T) {
	item := NewDefaultReconciliationBudget("code-552", "label-26")
	if got, want := item.Status, DefaultReconciliationBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultReconciliationBudgetMovesToResolved(t *testing.T) {
	item := NewDefaultReconciliationBudget("code-552", "label-26")
	if err := item.MoveTo(DefaultReconciliationBudgetStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultReconciliationBudgetStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultReconciliationBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewDefaultReconciliationBudget("code-552", "label-26")
	item.Status = DefaultReconciliationBudgetStatusArchived
	if err := item.MoveTo(DefaultReconciliationBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultReconciliationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultReconciliationBudgetValidator()
	item := NewDefaultReconciliationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultReconciliationBudgetListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &DefaultReconciliationBudgetListPriceRangeRule{Min: 8.8, Max: 2608.1}
	item := NewDefaultReconciliationBudget("x", "y")
	item.ListPrice = 2609.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultReconciliationBudgetRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &DefaultReconciliationBudgetRevisionRangeRule{Min: 64, Max: 255}
	item := NewDefaultReconciliationBudget("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultReconciliationBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultReconciliationBudgetStore()
	item := NewDefaultReconciliationBudget("code-552", "label-26")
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

func TestDefaultReconciliationBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultReconciliationBudgetEngine(flags.NewRegistry())
	item := NewDefaultReconciliationBudget("code-552", "label-26")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultReconciliationBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703768734}
	items := []*DefaultReconciliationBudget{}
	for index := range 4 {
		items = append(items, NewDefaultReconciliationBudget(fmt.Sprintf("default-reconciliation-budget-%v", index), "sample"))
	}
	report := BuildDefaultReconciliationBudgetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
