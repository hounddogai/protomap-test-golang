package review

import (
	"testing"
)

func TestPrimaryLocalizationPolicyStartsInCreated(t *testing.T) {
	item := NewPrimaryLocalizationPolicy("code-244", "title-658")
	if got, want := item.Status, PrimaryLocalizationPolicyStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryLocalizationPolicyMovesToValidated(t *testing.T) {
	item := NewPrimaryLocalizationPolicy("code-244", "title-658")
	if err := item.MoveTo(PrimaryLocalizationPolicyStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryLocalizationPolicyStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryLocalizationPolicyRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryLocalizationPolicy("code-244", "title-658")
	item.Status = PrimaryLocalizationPolicyStatusRetired
	if err := item.MoveTo(PrimaryLocalizationPolicyStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}
