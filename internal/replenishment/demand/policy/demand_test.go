package policy

import (
	"testing"
)

func TestDemandPolicyStartsInIdle(t *testing.T) {
	item := NewDemandPolicy("code-528", "title-203")
	if got, want := item.Status, DemandPolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandPolicyMovesToWarming(t *testing.T) {
	item := NewDemandPolicy("code-528", "title-203")
	if err := item.MoveTo(DemandPolicyStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandPolicyStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandPolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewDemandPolicy("code-528", "title-203")
	item.Status = DemandPolicyStatusStopped
	if err := item.MoveTo(DemandPolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
