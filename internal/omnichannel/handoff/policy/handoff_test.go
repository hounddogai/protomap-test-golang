package policy

import (
	"testing"
)

func TestHandoffPolicyStartsInProposed(t *testing.T) {
	item := NewHandoffPolicy("code-330", "label-119")
	if got, want := item.Status, HandoffPolicyStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffPolicyMovesToApproved(t *testing.T) {
	item := NewHandoffPolicy("code-330", "label-119")
	if err := item.MoveTo(HandoffPolicyStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffPolicyStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffPolicyRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoffPolicy("code-330", "label-119")
	item.Status = HandoffPolicyStatusWithdrawn
	if err := item.MoveTo(HandoffPolicyStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}
