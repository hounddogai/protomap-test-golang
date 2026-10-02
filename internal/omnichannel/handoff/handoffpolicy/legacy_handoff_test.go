package handoffpolicy

import (
	"testing"
)

func TestLegacyHandoffPolicyStartsInProposed(t *testing.T) {
	item := NewLegacyHandoffPolicy("code-553", "label-541")
	if got, want := item.Status, LegacyHandoffPolicyStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyHandoffPolicyMovesToApproved(t *testing.T) {
	item := NewLegacyHandoffPolicy("code-553", "label-541")
	if err := item.MoveTo(LegacyHandoffPolicyStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyHandoffPolicyStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyHandoffPolicyRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyHandoffPolicy("code-553", "label-541")
	item.Status = LegacyHandoffPolicyStatusWithdrawn
	if err := item.MoveTo(LegacyHandoffPolicyStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}
