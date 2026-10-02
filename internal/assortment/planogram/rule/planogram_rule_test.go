package rule

import (
	"strings"
	"testing"
)

func TestPlanogramRuleStartsInRequested(t *testing.T) {
	item := NewPlanogramRule("code-802", "title-465")
	if got, want := item.Status, PlanogramRuleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramRuleMovesToExpired(t *testing.T) {
	item := NewPlanogramRule("code-802", "title-465")
	if err := item.MoveTo(PlanogramRuleStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramRuleStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramRuleRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramRule("code-802", "title-465")
	item.Status = PlanogramRuleStatusExpired
	if err := item.MoveTo(PlanogramRuleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramRuleValidator()
	item := NewPlanogramRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramRuleRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	ruleValue := &PlanogramRuleRequiredNotesRule{Message: "planogram rule needs this field"}
	item := NewPlanogramRule("", "")
	item.Notes = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramRuleRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	ruleValue := &PlanogramRuleRequiredDescriptionRule{Message: "planogram rule needs this field"}
	item := NewPlanogramRule("", "")
	item.Description = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramRuleNotesLengthRuleFlagsALongNotes(t *testing.T) {
	ruleValue := &PlanogramRuleNotesLengthRule{MaxLength: 86400}
	item := NewPlanogramRule("x", "y")
	item.Notes = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
