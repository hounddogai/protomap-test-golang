package milestone

import (
	"testing"
)

func TestPrimaryRebatePolicyStartsInIdle(t *testing.T) {
	item := NewPrimaryRebatePolicy("code-669", "label-193")
	if got, want := item.Status, PrimaryRebatePolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryRebatePolicyMovesToDraining(t *testing.T) {
	item := NewPrimaryRebatePolicy("code-669", "label-193")
	if err := item.MoveTo(PrimaryRebatePolicyStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryRebatePolicyStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryRebatePolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewPrimaryRebatePolicy("code-669", "label-193")
	item.Status = PrimaryRebatePolicyStatusStopped
	if err := item.MoveTo(PrimaryRebatePolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
