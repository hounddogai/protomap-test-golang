package baseline

import (
	"testing"
)

func TestTieredScorecardPolicyStartsInRequested(t *testing.T) {
	item := NewTieredScorecardPolicy("code-150", "name-452")
	if got, want := item.Status, TieredScorecardPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredScorecardPolicyMovesToRevoked(t *testing.T) {
	item := NewTieredScorecardPolicy("code-150", "name-452")
	if err := item.MoveTo(TieredScorecardPolicyStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredScorecardPolicyStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredScorecardPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredScorecardPolicy("code-150", "name-452")
	item.Status = TieredScorecardPolicyStatusExpired
	if err := item.MoveTo(TieredScorecardPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
