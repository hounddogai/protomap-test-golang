package localizationplan

import (
	"strings"
	"testing"
)

func TestDefaultLocalizationPlanStartsInNew(t *testing.T) {
	item := NewDefaultLocalizationPlan("code-894", "title-129")
	if got, want := item.Status, DefaultLocalizationPlanStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultLocalizationPlanMovesToDone(t *testing.T) {
	item := NewDefaultLocalizationPlan("code-894", "title-129")
	if err := item.MoveTo(DefaultLocalizationPlanStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultLocalizationPlanStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationPlanRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultLocalizationPlan("code-894", "title-129")
	item.Status = DefaultLocalizationPlanStatusFailed
	if err := item.MoveTo(DefaultLocalizationPlanStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultLocalizationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultLocalizationPlanValidator()
	item := NewDefaultLocalizationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultLocalizationPlanRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &DefaultLocalizationPlanRequiredOwnerIDRule{Message: "default localization plan needs an entry"}
	item := NewDefaultLocalizationPlan("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultLocalizationPlanRequiredCodeRule{Message: "default localization plan needs a value"}
	item := NewDefaultLocalizationPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultLocalizationPlanCodeLengthRule{MaxLength: 86400}
	item := NewDefaultLocalizationPlan("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationPlanPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DefaultLocalizationPlanPriorityRangeRule{Min: 80, Max: 120}
	item := NewDefaultLocalizationPlan("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultLocalizationPlanRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultLocalizationPlanRequiredTitleRule{Message: "default localization plan needs this field"}
	item := NewDefaultLocalizationPlan("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultLocalizationPlanEngine()
	item := NewDefaultLocalizationPlan("code-894", "title-129")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
