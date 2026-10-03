package checkpoint

import (
	"testing"
)

func TestSettlementPolicyStartsInDraft(t *testing.T) {
	item := NewSettlementPolicy("code-647", "title-729")
	if got, want := item.Status, SettlementPolicyStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementPolicyMovesToPending(t *testing.T) {
	item := NewSettlementPolicy("code-647", "title-729")
	if err := item.MoveTo(SettlementPolicyStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementPolicyStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementPolicyRejectsMovesFromClosed(t *testing.T) {
	item := NewSettlementPolicy("code-647", "title-729")
	item.Status = SettlementPolicyStatusClosed
	if err := item.MoveTo(SettlementPolicyStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
