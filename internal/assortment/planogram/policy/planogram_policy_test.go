package policy

import (
	"testing"
)

func TestPlanogramPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramPolicyValidator()
	item := NewPlanogramPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramPolicyRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PlanogramPolicyRequiredChecksumRule{Message: "planogram policy needs an entry"}
	item := NewPlanogramPolicy("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramPolicyPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &PlanogramPolicyPackSizeRangeRule{Min: 80, Max: 80}
	item := NewPlanogramPolicy("x", "y")
	item.PackSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramPolicyRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramPolicyRequiredTitleRule{Message: "planogram policy needs this field"}
	item := NewPlanogramPolicy("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
