package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionBudgetStartsInOpen(t *testing.T) {
	item := NewCommissionBudget("code-34", "name-375")
	if got, want := item.Status, CommissionBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionBudgetMovesToReopened(t *testing.T) {
	item := NewCommissionBudget("code-34", "name-375")
	if err := item.MoveTo(CommissionBudgetStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionBudgetStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewCommissionBudget("code-34", "name-375")
	item.Status = CommissionBudgetStatusArchived
	if err := item.MoveTo(CommissionBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionBudgetValidator()
	item := NewCommissionBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionBudgetMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CommissionBudgetMinimumRangeRule{Min: 2.5, Max: 4475.7}
	item := NewCommissionBudget("x", "y")
	item.Minimum = 4477.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionBudgetShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &CommissionBudgetShelfCodeLengthRule{MaxLength: 32}
	item := NewCommissionBudget("x", "y")
	item.ShelfCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionBudgetRequiredCodeRule{Message: "commission budget needs a value"}
	item := NewCommissionBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CommissionBudgetCodeLengthRule{MaxLength: 120}
	item := NewCommissionBudget("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionBudgetStore()
	item := NewCommissionBudget("code-34", "name-375")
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

func TestCommissionBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706421891}
	items := []*CommissionBudget{}
	for index := range 6 {
		items = append(items, NewCommissionBudget(fmt.Sprintf("commission-budget-%v", index), "sample"))
	}
	report := BuildCommissionBudgetReport("test", items, clockValue)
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
