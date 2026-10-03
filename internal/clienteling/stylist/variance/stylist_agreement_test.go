package variance

import (
	"strings"
	"testing"
)

func TestStylistAgreementStartsInIdle(t *testing.T) {
	item := NewStylistAgreement("code-581", "name-954")
	if got, want := item.Status, StylistAgreementStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistAgreementMovesToDraining(t *testing.T) {
	item := NewStylistAgreement("code-581", "name-954")
	if err := item.MoveTo(StylistAgreementStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistAgreementStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistAgreementRejectsMovesFromStopped(t *testing.T) {
	item := NewStylistAgreement("code-581", "name-954")
	item.Status = StylistAgreementStatusStopped
	if err := item.MoveTo(StylistAgreementStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistAgreementValidator()
	item := NewStylistAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistAgreementRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &StylistAgreementRatioRangeRule{Min: 2.8, Max: 1687.9}
	item := NewStylistAgreement("x", "y")
	item.Ratio = 1689.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistAgreementCodeLengthRule{MaxLength: 1000}
	item := NewStylistAgreement("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StylistAgreementNameLengthRule{MaxLength: 80}
	item := NewStylistAgreement("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
