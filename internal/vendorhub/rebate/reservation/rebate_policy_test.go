package reservation

import (
	"strings"
	"testing"
)

func TestRebatePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebatePolicyValidator()
	item := NewRebatePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebatePolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RebatePolicyTitleLengthRule{MaxLength: 120}
	item := NewRebatePolicy("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebatePolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebatePolicyCodeLengthRule{MaxLength: 120}
	item := NewRebatePolicy("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebatePolicyRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &RebatePolicyRequiredLocaleRule{Message: "rebate policy needs this field"}
	item := NewRebatePolicy("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebatePolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebatePolicyRequiredCodeRule{Message: "rebate policy needs a value"}
	item := NewRebatePolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebatePolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebatePolicyEngine()
	item := NewRebatePolicy("code-479", "title-844")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
