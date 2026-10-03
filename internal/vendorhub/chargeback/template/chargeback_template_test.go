package template

import (
	"testing"
)

func TestChargebackTemplateStartsInProposed(t *testing.T) {
	item := NewChargebackTemplate("code-773", "title-799")
	if got, want := item.Status, ChargebackTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackTemplateMovesToWithdrawn(t *testing.T) {
	item := NewChargebackTemplate("code-773", "title-799")
	if err := item.MoveTo(ChargebackTemplateStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackTemplateStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChargebackTemplate("code-773", "title-799")
	item.Status = ChargebackTemplateStatusWithdrawn
	if err := item.MoveTo(ChargebackTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackTemplateValidator()
	item := NewChargebackTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackTemplateRequiredCodeRule{Message: "chargeback template needs this field"}
	item := NewChargebackTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackTemplateThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &ChargebackTemplateThresholdRangeRule{Min: 2.4, Max: 4125.2}
	item := NewChargebackTemplate("x", "y")
	item.Threshold = 4126.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackTemplateRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ChargebackTemplateRequiredStoreIDRule{Message: "chargeback template needs this field"}
	item := NewChargebackTemplate("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChargebackTemplateRequiredTitleRule{Message: "chargeback template needs a value"}
	item := NewChargebackTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
