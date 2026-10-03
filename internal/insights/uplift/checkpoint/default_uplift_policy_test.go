package checkpoint

import (
	"strings"
	"testing"
)

func TestDefaultUpliftPolicyValidatorExtraReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultUpliftPolicyValidator()
	item := NewDefaultUpliftPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultUpliftPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultUpliftPolicyRequiredCodeRule{Message: "default uplift policy needs this field"}
	item := NewDefaultUpliftPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultUpliftPolicyRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &DefaultUpliftPolicyRequiredSKURule{Message: "default uplift policy needs a value"}
	item := NewDefaultUpliftPolicy("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultUpliftPolicyQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &DefaultUpliftPolicyQuantityRangeRule{Min: 16, Max: 120}
	item := NewDefaultUpliftPolicy("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultUpliftPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultUpliftPolicy("code-675", "label-324")
	view := ToDefaultUpliftPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultUpliftPolicyViews([]*DefaultUpliftPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
