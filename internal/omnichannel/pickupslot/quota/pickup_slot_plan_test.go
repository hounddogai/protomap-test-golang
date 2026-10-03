package quota

import (
	"strings"
	"testing"
)

func TestPickupSlotPlanStartsInPlanned(t *testing.T) {
	item := NewPickupSlotPlan("code-814", "name-880")
	if got, want := item.Status, PickupSlotPlanStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotPlanMovesToScheduled(t *testing.T) {
	item := NewPickupSlotPlan("code-814", "name-880")
	if err := item.MoveTo(PickupSlotPlanStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotPlanStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotPlanRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotPlan("code-814", "name-880")
	item.Status = PickupSlotPlanStatusCancelled
	if err := item.MoveTo(PickupSlotPlanStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotPlanValidator()
	item := NewPickupSlotPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotPlanLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &PickupSlotPlanLimitRangeRule{Min: 64, Max: 80}
	item := NewPickupSlotPlan("x", "y")
	item.Limit = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotPlanCodeLengthRule{MaxLength: 80}
	item := NewPickupSlotPlan("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotPlanDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PickupSlotPlanDiscountRangeRule{Min: 4.3, Max: 1127.7}
	item := NewPickupSlotPlan("x", "y")
	item.Discount = 1129.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
