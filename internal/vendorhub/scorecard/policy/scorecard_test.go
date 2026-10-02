package policy

import (
	"testing"
)

func TestScorecardPolicyStartsInIdle(t *testing.T) {
	item := NewScorecardPolicy("code-836", "label-778")
	if got, want := item.Status, ScorecardPolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardPolicyMovesToStopped(t *testing.T) {
	item := NewScorecardPolicy("code-836", "label-778")
	if err := item.MoveTo(ScorecardPolicyStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardPolicyStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardPolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewScorecardPolicy("code-836", "label-778")
	item.Status = ScorecardPolicyStatusStopped
	if err := item.MoveTo(ScorecardPolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
