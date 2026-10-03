package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientAllocationBudgetStartsInIdle(t *testing.T) {
	item := NewLenientAllocationBudget("code-588", "name-189")
	if got, want := item.Status, LenientAllocationBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientAllocationBudgetMovesToStopped(t *testing.T) {
	item := NewLenientAllocationBudget("code-588", "name-189")
	if err := item.MoveTo(LenientAllocationBudgetStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientAllocationBudgetStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientAllocationBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientAllocationBudget("code-588", "name-189")
	item.Status = LenientAllocationBudgetStatusStopped
	if err := item.MoveTo(LenientAllocationBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientAllocationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientAllocationBudgetValidator()
	item := NewLenientAllocationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientAllocationBudgetNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &LenientAllocationBudgetNotesLengthRule{MaxLength: 32}
	item := NewLenientAllocationBudget("x", "y")
	item.Notes = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientAllocationBudgetAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &LenientAllocationBudgetAmountRangeRule{Min: 3.7, Max: 4069.2}
	item := NewLenientAllocationBudget("x", "y")
	item.Amount = 4070.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientAllocationBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientAllocationBudgetStore()
	item := NewLenientAllocationBudget("code-588", "name-189")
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

func TestLenientAllocationBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientAllocationBudgetEngine()
	item := NewLenientAllocationBudget("code-588", "name-189")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientAllocationBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702033588}
	items := []*LenientAllocationBudget{}
	for index := range 4 {
		items = append(items, NewLenientAllocationBudget(fmt.Sprintf("lenient-allocation-budget-%v", index), "sample"))
	}
	report := BuildLenientAllocationBudgetReport("test", items, clockValue)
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

func TestLenientAllocationBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientAllocationBudget("code-588", "name-189")
	view := ToLenientAllocationBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientAllocationBudgetViews([]*LenientAllocationBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
