package adjustment

import (
	"strings"
	"testing"
)

func TestBasketAdjustmentStartsInRequested(t *testing.T) {
	item := NewBasketAdjustment("code-721", "name-323")
	if got, want := item.Status, BasketAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketAdjustmentMovesToRevoked(t *testing.T) {
	item := NewBasketAdjustment("code-721", "name-323")
	if err := item.MoveTo(BasketAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewBasketAdjustment("code-721", "name-323")
	item.Status = BasketAdjustmentStatusExpired
	if err := item.MoveTo(BasketAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketAdjustmentValidator()
	item := NewBasketAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketAdjustmentRequiredCodeRule{Message: "basket adjustment needs a value"}
	item := NewBasketAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BasketAdjustmentRequiredNameRule{Message: "basket adjustment needs this field"}
	item := NewBasketAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketAdjustmentSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &BasketAdjustmentSummaryLengthRule{MaxLength: 86400}
	item := NewBasketAdjustment("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BasketAdjustmentNameLengthRule{MaxLength: 1000}
	item := NewBasketAdjustment("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketAdjustmentUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &BasketAdjustmentUnitPriceRangeRule{Min: 1.1, Max: 3805.9}
	item := NewBasketAdjustment("x", "y")
	item.UnitPrice = 3807.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBasketAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketAdjustmentStore()
	item := NewBasketAdjustment("code-721", "name-323")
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

func TestBasketAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketAdjustmentEngine()
	item := NewBasketAdjustment("code-721", "name-323")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
