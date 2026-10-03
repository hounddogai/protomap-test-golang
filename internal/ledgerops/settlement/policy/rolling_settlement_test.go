package policy

import (
	"testing"
)

func TestRollingSettlementPolicyStartsInOpen(t *testing.T) {
	item := NewRollingSettlementPolicy("code-253", "name-774")
	if got, want := item.Status, RollingSettlementPolicyStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingSettlementPolicyMovesToArchived(t *testing.T) {
	item := NewRollingSettlementPolicy("code-253", "name-774")
	if err := item.MoveTo(RollingSettlementPolicyStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingSettlementPolicyStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingSettlementPolicyRejectsMovesFromArchived(t *testing.T) {
	item := NewRollingSettlementPolicy("code-253", "name-774")
	item.Status = RollingSettlementPolicyStatusArchived
	if err := item.MoveTo(RollingSettlementPolicyStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}
