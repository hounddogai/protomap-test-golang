package ledger

import (
	"testing"
)

func TestPendingAccrualPolicyStartsInProposed(t *testing.T) {
	item := NewPendingAccrualPolicy("code-738", "label-716")
	if got, want := item.Status, PendingAccrualPolicyStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingAccrualPolicyMovesToApproved(t *testing.T) {
	item := NewPendingAccrualPolicy("code-738", "label-716")
	if err := item.MoveTo(PendingAccrualPolicyStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingAccrualPolicyStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingAccrualPolicyRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPendingAccrualPolicy("code-738", "label-716")
	item.Status = PendingAccrualPolicyStatusWithdrawn
	if err := item.MoveTo(PendingAccrualPolicyStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}
