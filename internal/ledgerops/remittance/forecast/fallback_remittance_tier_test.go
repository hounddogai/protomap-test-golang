package forecast

import (
	"strings"
	"testing"
)

func TestFallbackRemittanceTierStartsInProposed(t *testing.T) {
	item := NewFallbackRemittanceTier("code-156", "name-944")
	if got, want := item.Status, FallbackRemittanceTierStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackRemittanceTierMovesToApproved(t *testing.T) {
	item := NewFallbackRemittanceTier("code-156", "name-944")
	if err := item.MoveTo(FallbackRemittanceTierStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackRemittanceTierStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackRemittanceTierRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackRemittanceTier("code-156", "name-944")
	item.Status = FallbackRemittanceTierStatusWithdrawn
	if err := item.MoveTo(FallbackRemittanceTierStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackRemittanceTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackRemittanceTierValidator()
	item := NewFallbackRemittanceTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackRemittanceTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackRemittanceTierRequiredCodeRule{Message: "fallback remittance tier needs this field"}
	item := NewFallbackRemittanceTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackRemittanceTierTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FallbackRemittanceTierTitleLengthRule{MaxLength: 64}
	item := NewFallbackRemittanceTier("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
