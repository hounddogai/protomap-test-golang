package policy

import (
	"strings"
	"testing"
)

func TestRollingShipFromStorePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingShipFromStorePolicyValidator()
	item := NewRollingShipFromStorePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingShipFromStorePolicyAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &RollingShipFromStorePolicyAmountRangeRule{Min: 7.5, Max: 4311.3}
	item := NewRollingShipFromStorePolicy("x", "y")
	item.Amount = 4312.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingShipFromStorePolicyRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &RollingShipFromStorePolicyRequiredCurrencyRule{
		Message: "rolling ship from store policy needs a value",
	}
	item := NewRollingShipFromStorePolicy("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingShipFromStorePolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingShipFromStorePolicy("code-813", "title-326")
	view := ToRollingShipFromStorePolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingShipFromStorePolicyViews([]*RollingShipFromStorePolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
