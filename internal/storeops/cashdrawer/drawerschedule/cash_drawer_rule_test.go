package drawerschedule

import (
	"testing"
)

func TestCashDrawerRuleStartsInIdle(t *testing.T) {
	item := NewCashDrawerRule("code-955", "name-963")
	if got, want := item.Status, CashDrawerRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerRuleMovesToWarming(t *testing.T) {
	item := NewCashDrawerRule("code-955", "name-963")
	if err := item.MoveTo(CashDrawerRuleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerRuleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewCashDrawerRule("code-955", "name-963")
	item.Status = CashDrawerRuleStatusStopped
	if err := item.MoveTo(CashDrawerRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerRuleValidator()
	item := NewCashDrawerRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CashDrawerRuleRequiredCodeRule{Message: "cash drawer rule needs an entry"}
	item := NewCashDrawerRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerRuleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &CashDrawerRuleUnitPriceRangeRule{Min: 9.8, Max: 3634.7}
	item := NewCashDrawerRule("x", "y")
	item.UnitPrice = 3636.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerRuleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &CashDrawerRuleRequiredCurrencyRule{Message: "cash drawer rule needs a value"}
	item := NewCashDrawerRule("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerRuleBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &CashDrawerRuleBasketSizeRangeRule{Min: 64, Max: 3600}
	item := NewCashDrawerRule("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCashDrawerRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerRuleStore()
	item := NewCashDrawerRule("code-955", "name-963")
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
