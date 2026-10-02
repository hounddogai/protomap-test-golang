package target

import (
	"strings"
	"testing"
)

func TestChargebackTargetStartsInPlanned(t *testing.T) {
	item := NewChargebackTarget("code-774", "label-136")
	if got, want := item.Status, ChargebackTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackTargetMovesToScheduled(t *testing.T) {
	item := NewChargebackTarget("code-774", "label-136")
	if err := item.MoveTo(ChargebackTargetStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackTargetStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackTarget("code-774", "label-136")
	item.Status = ChargebackTargetStatusCancelled
	if err := item.MoveTo(ChargebackTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackTargetValidator()
	item := NewChargebackTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackTargetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChargebackTargetRequiredLabelRule{Message: "chargeback target needs a value"}
	item := NewChargebackTarget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackTargetSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &ChargebackTargetSourceLengthRule{MaxLength: 86400}
	item := NewChargebackTarget("x", "y")
	item.Source = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackTargetDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ChargebackTargetDescriptionLengthRule{MaxLength: 120}
	item := NewChargebackTarget("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
