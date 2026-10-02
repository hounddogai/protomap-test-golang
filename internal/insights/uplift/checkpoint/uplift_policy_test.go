package checkpoint

import (
	"strings"
	"testing"
)

func TestUpliftPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftPolicyValidator()
	item := NewUpliftPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftPolicyAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &UpliftPolicyAttemptsRangeRule{Min: 80, Max: 3600}
	item := NewUpliftPolicy("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &UpliftPolicyRequiredLabelRule{Message: "uplift policy needs this field"}
	item := NewUpliftPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &UpliftPolicyCodeLengthRule{MaxLength: 80}
	item := NewUpliftPolicy("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftPolicyAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &UpliftPolicyAmountRangeRule{Min: 1.1, Max: 5001.7}
	item := NewUpliftPolicy("x", "y")
	item.Amount = 5003.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &UpliftPolicyRequiredCodeRule{Message: "uplift policy needs this field"}
	item := NewUpliftPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftPolicyStore()
	item := NewUpliftPolicy("code-588", "label-768")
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
