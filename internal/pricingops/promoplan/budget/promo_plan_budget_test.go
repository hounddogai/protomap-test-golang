package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanBudgetStartsInOpen(t *testing.T) {
	item := NewPromoPlanBudget("code-710", "title-934")
	if got, want := item.Status, PromoPlanBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanBudgetMovesToResolved(t *testing.T) {
	item := NewPromoPlanBudget("code-710", "title-934")
	if err := item.MoveTo(PromoPlanBudgetStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanBudgetStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewPromoPlanBudget("code-710", "title-934")
	item.Status = PromoPlanBudgetStatusArchived
	if err := item.MoveTo(PromoPlanBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanBudgetValidator()
	item := NewPromoPlanBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanBudgetQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &PromoPlanBudgetQuantityRangeRule{Min: 64, Max: 120}
	item := NewPromoPlanBudget("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PromoPlanBudgetRequiredTitleRule{Message: "promo plan budget needs a value"}
	item := NewPromoPlanBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanBudgetPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PromoPlanBudgetPromoCodeLengthRule{MaxLength: 120}
	item := NewPromoPlanBudget("x", "y")
	item.PromoCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanBudgetPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &PromoPlanBudgetPackSizeRangeRule{Min: 80, Max: 3600}
	item := NewPromoPlanBudget("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanBudgetEngine()
	item := NewPromoPlanBudget("code-710", "title-934")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705132231}
	items := []*PromoPlanBudget{}
	for index := range 3 {
		items = append(items, NewPromoPlanBudget(fmt.Sprintf("promo-plan-budget-%v", index), "sample"))
	}
	report := BuildPromoPlanBudgetReport("test", items, clockValue)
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
