package bundle

import (
	"testing"
)

func TestOnboardingPolicyStartsInDraft(t *testing.T) {
	item := NewOnboardingPolicy("code-58", "name-448")
	if got, want := item.Status, OnboardingPolicyStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingPolicyMovesToSuspended(t *testing.T) {
	item := NewOnboardingPolicy("code-58", "name-448")
	if err := item.MoveTo(OnboardingPolicyStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingPolicyStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingPolicyRejectsMovesFromClosed(t *testing.T) {
	item := NewOnboardingPolicy("code-58", "name-448")
	item.Status = OnboardingPolicyStatusClosed
	if err := item.MoveTo(OnboardingPolicyStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
