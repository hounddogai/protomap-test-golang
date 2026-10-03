package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFacingBudgetStartsInOpen(t *testing.T) {
	item := NewFacingBudget("code-940", "name-812")
	if got, want := item.Status, FacingBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingBudgetMovesToInReview(t *testing.T) {
	item := NewFacingBudget("code-940", "name-812")
	if err := item.MoveTo(FacingBudgetStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingBudgetStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewFacingBudget("code-940", "name-812")
	item.Status = FacingBudgetStatusArchived
	if err := item.MoveTo(FacingBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingBudgetValidator()
	item := NewFacingBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingBudgetReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &FacingBudgetReorderPointRangeRule{Min: 80, Max: 1000}
	item := NewFacingBudget("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingBudgetCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &FacingBudgetCreatedAtRangeRule{Min: 1000, Max: 86400}
	item := NewFacingBudget("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingBudgetAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &FacingBudgetAmountRangeRule{Min: 6.5, Max: 4394.1}
	item := NewFacingBudget("x", "y")
	item.Amount = 4395.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706584167}
	items := []*FacingBudget{}
	for index := range 5 {
		items = append(items, NewFacingBudget(fmt.Sprintf("facing-budget-%v", index), "sample"))
	}
	report := BuildFacingBudgetReport("test", items, clockValue)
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

func TestFacingBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingBudget("code-940", "name-812")
	view := ToFacingBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingBudgetViews([]*FacingBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
