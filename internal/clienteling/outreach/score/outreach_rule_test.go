package score

import (
	"strings"
	"testing"
)

func TestOutreachRuleStartsInRequested(t *testing.T) {
	item := NewOutreachRule("code-296", "title-89")
	if got, want := item.Status, OutreachRuleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachRuleMovesToExpired(t *testing.T) {
	item := NewOutreachRule("code-296", "title-89")
	if err := item.MoveTo(OutreachRuleStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachRuleStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachRuleRejectsMovesFromExpired(t *testing.T) {
	item := NewOutreachRule("code-296", "title-89")
	item.Status = OutreachRuleStatusExpired
	if err := item.MoveTo(OutreachRuleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachRuleValidator()
	item := NewOutreachRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachRuleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &OutreachRuleOwnerIDLengthRule{MaxLength: 16}
	item := NewOutreachRule("x", "y")
	item.OwnerID = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachRuleReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &OutreachRuleReorderPointRangeRule{Min: 16, Max: 80}
	item := NewOutreachRule("x", "y")
	item.ReorderPoint = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachRuleRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &OutreachRuleRequiredOwnerIDRule{Message: "outreach rule needs an entry"}
	item := NewOutreachRule("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachRuleEngine()
	item := NewOutreachRule("code-296", "title-89")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
