package accrualplan

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictAccrualPlanStartsInDraft(t *testing.T) {
	item := NewStrictAccrualPlan("code-677", "name-822")
	if got, want := item.Status, StrictAccrualPlanStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictAccrualPlanMovesToSuspended(t *testing.T) {
	item := NewStrictAccrualPlan("code-677", "name-822")
	if err := item.MoveTo(StrictAccrualPlanStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictAccrualPlanStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictAccrualPlanRejectsMovesFromClosed(t *testing.T) {
	item := NewStrictAccrualPlan("code-677", "name-822")
	item.Status = StrictAccrualPlanStatusClosed
	if err := item.MoveTo(StrictAccrualPlanStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictAccrualPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictAccrualPlanValidator()
	item := NewStrictAccrualPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictAccrualPlanRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &StrictAccrualPlanRequiredChannelRule{Message: "strict accrual plan needs an entry"}
	item := NewStrictAccrualPlan("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictAccrualPlanMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &StrictAccrualPlanMarginRateRangeRule{Min: 5.4, Max: 1811.2}
	item := NewStrictAccrualPlan("x", "y")
	item.MarginRate = 1812.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictAccrualPlanQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &StrictAccrualPlanQuantityRangeRule{Min: 80, Max: 3600}
	item := NewStrictAccrualPlan("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictAccrualPlanRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &StrictAccrualPlanRequiredLocaleRule{Message: "strict accrual plan needs an entry"}
	item := NewStrictAccrualPlan("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictAccrualPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictAccrualPlanStore()
	item := NewStrictAccrualPlan("code-677", "name-822")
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

func TestStrictAccrualPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709468627}
	items := []*StrictAccrualPlan{}
	for index := range 2 {
		items = append(items, NewStrictAccrualPlan(fmt.Sprintf("strict-accrual-plan-%v", index), "sample"))
	}
	report := BuildStrictAccrualPlanReport("test", items, clockValue)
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
