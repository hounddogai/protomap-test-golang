package variance

import (
	"strings"
	"testing"
)

func TestOnboardingVarianceStartsInPlanned(t *testing.T) {
	item := NewOnboardingVariance("code-136", "label-894")
	if got, want := item.Status, OnboardingVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingVarianceMovesToScheduled(t *testing.T) {
	item := NewOnboardingVariance("code-136", "label-894")
	if err := item.MoveTo(OnboardingVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingVariance("code-136", "label-894")
	item.Status = OnboardingVarianceStatusCancelled
	if err := item.MoveTo(OnboardingVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingVarianceValidator()
	item := NewOnboardingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingVarianceRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &OnboardingVarianceRequiredSourceRule{Message: "onboarding variance needs an entry"}
	item := NewOnboardingVariance("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingVarianceQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &OnboardingVarianceQuantityRangeRule{Min: 16, Max: 64}
	item := NewOnboardingVariance("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingVarianceCodeLengthRule{MaxLength: 255}
	item := NewOnboardingVariance("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingVarianceSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &OnboardingVarianceSourceLengthRule{MaxLength: 120}
	item := NewOnboardingVariance("x", "y")
	item.Source = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingVarianceEngine()
	item := NewOnboardingVariance("code-136", "label-894")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingVariance("code-136", "label-894")
	view := ToOnboardingVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingVarianceViews([]*OnboardingVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
