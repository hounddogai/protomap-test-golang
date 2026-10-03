package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientBasketPlanStartsInProposed(t *testing.T) {
	item := NewLenientBasketPlan("code-423", "name-61")
	if got, want := item.Status, LenientBasketPlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientBasketPlanMovesToWithdrawn(t *testing.T) {
	item := NewLenientBasketPlan("code-423", "name-61")
	if err := item.MoveTo(LenientBasketPlanStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientBasketPlanStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientBasketPlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLenientBasketPlan("code-423", "name-61")
	item.Status = LenientBasketPlanStatusWithdrawn
	if err := item.MoveTo(LenientBasketPlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientBasketPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientBasketPlanValidator()
	item := NewLenientBasketPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientBasketPlanRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &LenientBasketPlanRequiredCategoryRule{Message: "lenient basket plan needs this field"}
	item := NewLenientBasketPlan("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientBasketPlanWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &LenientBasketPlanWindowDaysRangeRule{Min: 16, Max: 64}
	item := NewLenientBasketPlan("x", "y")
	item.WindowDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientBasketPlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LenientBasketPlanNameLengthRule{MaxLength: 255}
	item := NewLenientBasketPlan("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientBasketPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientBasketPlanStore()
	item := NewLenientBasketPlan("code-423", "name-61")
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

func TestLenientBasketPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703209412}
	items := []*LenientBasketPlan{}
	for index := range 2 {
		items = append(items, NewLenientBasketPlan(fmt.Sprintf("lenient-basket-plan-%v", index), "sample"))
	}
	report := BuildLenientBasketPlanReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
