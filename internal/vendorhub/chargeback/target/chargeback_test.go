package target

import (
	"testing"
)

func TestChargebackPolicyStartsInPlanned(t *testing.T) {
	item := NewChargebackPolicy("code-477", "title-777")
	if got, want := item.Status, ChargebackPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackPolicyMovesToInProgress(t *testing.T) {
	item := NewChargebackPolicy("code-477", "title-777")
	if err := item.MoveTo(ChargebackPolicyStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackPolicyStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackPolicy("code-477", "title-777")
	item.Status = ChargebackPolicyStatusCancelled
	if err := item.MoveTo(ChargebackPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
