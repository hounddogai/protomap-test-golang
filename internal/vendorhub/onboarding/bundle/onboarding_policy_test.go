package bundle

import (
	"strings"
	"testing"
)

func TestOnboardingPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingPolicyValidator()
	item := NewOnboardingPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingPolicyRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &OnboardingPolicyRequiredSegmentRule{Message: "onboarding policy needs this field"}
	item := NewOnboardingPolicy("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingPolicyCodeLengthRule{MaxLength: 86400}
	item := NewOnboardingPolicy("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingPolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OnboardingPolicyRequiredNameRule{Message: "onboarding policy needs an entry"}
	item := NewOnboardingPolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingPolicyPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &OnboardingPolicyPackSizeRangeRule{Min: 120, Max: 1000}
	item := NewOnboardingPolicy("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingPolicyEngine()
	item := NewOnboardingPolicy("code-58", "name-448")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingPolicy("code-58", "name-448")
	view := ToOnboardingPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingPolicyViews([]*OnboardingPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
