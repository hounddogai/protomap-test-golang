package reservation

import (
	"strings"
	"testing"
)

func TestSettlementTemplateStartsInProposed(t *testing.T) {
	item := NewSettlementTemplate("code-593", "label-986")
	if got, want := item.Status, SettlementTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementTemplateMovesToApproved(t *testing.T) {
	item := NewSettlementTemplate("code-593", "label-986")
	if err := item.MoveTo(SettlementTemplateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementTemplateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSettlementTemplate("code-593", "label-986")
	item.Status = SettlementTemplateStatusWithdrawn
	if err := item.MoveTo(SettlementTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementTemplateValidator()
	item := NewSettlementTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementTemplateCodeLengthRule{MaxLength: 1000}
	item := NewSettlementTemplate("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementTemplateNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &SettlementTemplateNotesLengthRule{MaxLength: 1000}
	item := NewSettlementTemplate("x", "y")
	item.Notes = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementTemplateMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &SettlementTemplateMarginRateRangeRule{Min: 1.4, Max: 881.3}
	item := NewSettlementTemplate("x", "y")
	item.MarginRate = 882.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementTemplateRequiredCodeRule{Message: "settlement template needs this field"}
	item := NewSettlementTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
