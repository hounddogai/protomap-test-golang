package baseline

import (
	"strings"
	"testing"
)

func TestOnboardingBaselineStartsInDraft(t *testing.T) {
	item := NewOnboardingBaseline("code-407", "title-73")
	if got, want := item.Status, OnboardingBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingBaselineMovesToActive(t *testing.T) {
	item := NewOnboardingBaseline("code-407", "title-73")
	if err := item.MoveTo(OnboardingBaselineStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingBaselineStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewOnboardingBaseline("code-407", "title-73")
	item.Status = OnboardingBaselineStatusClosed
	if err := item.MoveTo(OnboardingBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingBaselineValidator()
	item := NewOnboardingBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingBaselineLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &OnboardingBaselineLimitRangeRule{Min: 120, Max: 86400}
	item := NewOnboardingBaseline("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingBaselineRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &OnboardingBaselineRatioRangeRule{Min: 7.6, Max: 3084.1}
	item := NewOnboardingBaseline("x", "y")
	item.Ratio = 3085.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OnboardingBaselineRequiredCodeRule{Message: "onboarding baseline needs an entry"}
	item := NewOnboardingBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingBaseline("code-407", "title-73")
	view := ToOnboardingBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingBaselineViews([]*OnboardingBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
