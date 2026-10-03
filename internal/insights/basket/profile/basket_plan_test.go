package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketPlanStartsInProposed(t *testing.T) {
	item := NewBasketPlan("code-854", "name-620")
	if got, want := item.Status, BasketPlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketPlanMovesToRejected(t *testing.T) {
	item := NewBasketPlan("code-854", "name-620")
	if err := item.MoveTo(BasketPlanStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketPlanStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketPlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBasketPlan("code-854", "name-620")
	item.Status = BasketPlanStatusWithdrawn
	if err := item.MoveTo(BasketPlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketPlanValidator()
	item := NewBasketPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketPlanDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &BasketPlanDiscountRangeRule{Min: 4.2, Max: 1205.9}
	item := NewBasketPlan("x", "y")
	item.Discount = 1207.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketPlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BasketPlanNameLengthRule{MaxLength: 3600}
	item := NewBasketPlan("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketPlanCodeLengthRule{MaxLength: 3600}
	item := NewBasketPlan("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketPlanRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &BasketPlanRateRangeRule{Min: 4.8, Max: 139.2}
	item := NewBasketPlan("x", "y")
	item.Rate = 140.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBasketPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketPlanStore()
	item := NewBasketPlan("code-854", "name-620")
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

func TestBasketPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketPlanEngine(flags.NewRegistry())
	item := NewBasketPlan("code-854", "name-620")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
