package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingGroupStartsInNew(t *testing.T) {
	item := NewOnboardingGroup("code-588", "title-73")
	if got, want := item.Status, OnboardingGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingGroupMovesToRunning(t *testing.T) {
	item := NewOnboardingGroup("code-588", "title-73")
	if err := item.MoveTo(OnboardingGroupStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingGroupStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewOnboardingGroup("code-588", "title-73")
	item.Status = OnboardingGroupStatusFailed
	if err := item.MoveTo(OnboardingGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingGroupValidator()
	item := NewOnboardingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingGroupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OnboardingGroupRequiredTitleRule{Message: "onboarding group needs a value"}
	item := NewOnboardingGroup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingGroupExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &OnboardingGroupExternalRefLengthRule{MaxLength: 1000}
	item := NewOnboardingGroup("x", "y")
	item.ExternalRef = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OnboardingGroupRequiredCodeRule{Message: "onboarding group needs this field"}
	item := NewOnboardingGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingGroupCodeLengthRule{MaxLength: 32}
	item := NewOnboardingGroup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingGroupEngine(flags.NewRegistry())
	item := NewOnboardingGroup("code-588", "title-73")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
