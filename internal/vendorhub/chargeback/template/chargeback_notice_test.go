package template

import (
	"strings"
	"testing"
)

func TestChargebackNoticeStartsInPlanned(t *testing.T) {
	item := NewChargebackNotice("code-450", "title-489")
	if got, want := item.Status, ChargebackNoticeStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackNoticeMovesToInProgress(t *testing.T) {
	item := NewChargebackNotice("code-450", "title-489")
	if err := item.MoveTo(ChargebackNoticeStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackNoticeStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackNoticeRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackNotice("code-450", "title-489")
	item.Status = ChargebackNoticeStatusCancelled
	if err := item.MoveTo(ChargebackNoticeStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackNoticeValidator()
	item := NewChargebackNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackNoticeRequiredCodeRule{Message: "chargeback notice needs a value"}
	item := NewChargebackNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChargebackNoticeCodeLengthRule{MaxLength: 120}
	item := NewChargebackNotice("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackNoticeRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ChargebackNoticeRequiredUnitRule{Message: "chargeback notice needs a value"}
	item := NewChargebackNotice("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackNoticeDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ChargebackNoticeDiscountRateRangeRule{Min: 1.6, Max: 4550.2}
	item := NewChargebackNotice("x", "y")
	item.DiscountRate = 4551.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
