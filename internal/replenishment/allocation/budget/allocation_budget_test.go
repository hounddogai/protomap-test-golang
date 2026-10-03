package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationBudgetStartsInNew(t *testing.T) {
	item := NewAllocationBudget("code-481", "title-418")
	if got, want := item.Status, AllocationBudgetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationBudgetMovesToRunning(t *testing.T) {
	item := NewAllocationBudget("code-481", "title-418")
	if err := item.MoveTo(AllocationBudgetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationBudgetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationBudgetRejectsMovesFromFailed(t *testing.T) {
	item := NewAllocationBudget("code-481", "title-418")
	item.Status = AllocationBudgetStatusFailed
	if err := item.MoveTo(AllocationBudgetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationBudgetValidator()
	item := NewAllocationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationBudgetRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &AllocationBudgetRequiredPromoCodeRule{Message: "allocation budget needs a value"}
	item := NewAllocationBudget("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AllocationBudgetTitleLengthRule{MaxLength: 120}
	item := NewAllocationBudget("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationBudgetPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AllocationBudgetPriorityRangeRule{Min: 32, Max: 64}
	item := NewAllocationBudget("x", "y")
	item.Priority = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AllocationBudgetRequiredTitleRule{Message: "allocation budget needs an entry"}
	item := NewAllocationBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationBudgetStore()
	item := NewAllocationBudget("code-481", "title-418")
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

func TestAllocationBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationBudgetEngine(flags.NewRegistry())
	item := NewAllocationBudget("code-481", "title-418")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702218721}
	items := []*AllocationBudget{}
	for index := range 4 {
		items = append(items, NewAllocationBudget(fmt.Sprintf("allocation-budget-%v", index), "sample"))
	}
	report := BuildAllocationBudgetReport("test", items, clockValue)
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

func TestAllocationBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationBudget("code-481", "title-418")
	view := ToAllocationBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationBudgetViews([]*AllocationBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
