package variance

import (
	"testing"
)

func TestStylistPolicyStartsInPlanned(t *testing.T) {
	item := NewStylistPolicy("code-930", "name-258")
	if got, want := item.Status, StylistPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistPolicyMovesToScheduled(t *testing.T) {
	item := NewStylistPolicy("code-930", "name-258")
	if err := item.MoveTo(StylistPolicyStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistPolicyStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistPolicy("code-930", "name-258")
	item.Status = StylistPolicyStatusCancelled
	if err := item.MoveTo(StylistPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
