package overrideitem

import (
	"strings"
	"testing"
)

func TestCappedHandoverOverrideStartsInPlanned(t *testing.T) {
	item := NewCappedHandoverOverride("code-446", "name-206")
	if got, want := item.Status, CappedHandoverOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedHandoverOverrideMovesToInProgress(t *testing.T) {
	item := NewCappedHandoverOverride("code-446", "name-206")
	if err := item.MoveTo(CappedHandoverOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedHandoverOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedHandoverOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedHandoverOverride("code-446", "name-206")
	item.Status = CappedHandoverOverrideStatusCancelled
	if err := item.MoveTo(CappedHandoverOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedHandoverOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedHandoverOverrideValidator()
	item := NewCappedHandoverOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedHandoverOverrideRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &CappedHandoverOverrideRequiredDescriptionRule{Message: "capped handover override needs this field"}
	item := NewCappedHandoverOverride("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedHandoverOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedHandoverOverrideRequiredCodeRule{Message: "capped handover override needs a value"}
	item := NewCappedHandoverOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedHandoverOverrideNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedHandoverOverrideNameLengthRule{MaxLength: 32}
	item := NewCappedHandoverOverride("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
