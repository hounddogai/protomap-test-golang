package policy

import (
	"testing"
)

func TestPayoutHoldPolicyStartsInProposed(t *testing.T) {
	item := NewPayoutHoldPolicy("code-903", "label-565")
	if got, want := item.Status, PayoutHoldPolicyStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldPolicyMovesToApproved(t *testing.T) {
	item := NewPayoutHoldPolicy("code-903", "label-565")
	if err := item.MoveTo(PayoutHoldPolicyStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldPolicyStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldPolicyRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPayoutHoldPolicy("code-903", "label-565")
	item.Status = PayoutHoldPolicyStatusWithdrawn
	if err := item.MoveTo(PayoutHoldPolicyStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}
