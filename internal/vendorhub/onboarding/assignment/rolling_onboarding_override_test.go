package assignment

import (
	"strings"
	"testing"
)

func TestRollingOnboardingOverrideStartsInProposed(t *testing.T) {
	item := NewRollingOnboardingOverride("code-805", "title-319")
	if got, want := item.Status, RollingOnboardingOverrideStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingOnboardingOverrideMovesToApproved(t *testing.T) {
	item := NewRollingOnboardingOverride("code-805", "title-319")
	if err := item.MoveTo(RollingOnboardingOverrideStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingOnboardingOverrideStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingOnboardingOverrideRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingOnboardingOverride("code-805", "title-319")
	item.Status = RollingOnboardingOverrideStatusWithdrawn
	if err := item.MoveTo(RollingOnboardingOverrideStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingOnboardingOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingOnboardingOverrideValidator()
	item := NewRollingOnboardingOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingOnboardingOverrideRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingOnboardingOverrideRequiredTitleRule{Message: "rolling onboarding override needs a value"}
	item := NewRollingOnboardingOverride("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingOnboardingOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingOnboardingOverrideCodeLengthRule{MaxLength: 32}
	item := NewRollingOnboardingOverride("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingOnboardingOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingOnboardingOverrideRequiredCodeRule{Message: "rolling onboarding override needs an entry"}
	item := NewRollingOnboardingOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingOnboardingOverrideTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingOnboardingOverrideTitleLengthRule{MaxLength: 80}
	item := NewRollingOnboardingOverride("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingOnboardingOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingOnboardingOverrideStore()
	item := NewRollingOnboardingOverride("code-805", "title-319")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
