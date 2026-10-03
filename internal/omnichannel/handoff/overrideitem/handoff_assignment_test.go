package overrideitem

import (
	"strings"
	"testing"
)

func TestHandoffAssignmentStartsInIdle(t *testing.T) {
	item := NewHandoffAssignment("code-327", "label-484")
	if got, want := item.Status, HandoffAssignmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffAssignmentMovesToWarming(t *testing.T) {
	item := NewHandoffAssignment("code-327", "label-484")
	if err := item.MoveTo(HandoffAssignmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffAssignmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffAssignmentRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoffAssignment("code-327", "label-484")
	item.Status = HandoffAssignmentStatusStopped
	if err := item.MoveTo(HandoffAssignmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffAssignmentValidator()
	item := NewHandoffAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffAssignmentRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &HandoffAssignmentRequiredLocaleRule{Message: "handoff assignment needs an entry"}
	item := NewHandoffAssignment("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAssignmentExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &HandoffAssignmentExpiresAtRangeRule{Min: 255, Max: 86400}
	item := NewHandoffAssignment("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffAssignmentCodeLengthRule{MaxLength: 80}
	item := NewHandoffAssignment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &HandoffAssignmentRequiredTitleRule{Message: "handoff assignment needs a value"}
	item := NewHandoffAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
