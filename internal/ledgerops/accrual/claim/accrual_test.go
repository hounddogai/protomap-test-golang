package claim

import (
	"testing"
)

func TestAccrualPolicyStartsInDraft(t *testing.T) {
	item := NewAccrualPolicy("code-368", "title-197")
	if got, want := item.Status, AccrualPolicyStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualPolicyMovesToActive(t *testing.T) {
	item := NewAccrualPolicy("code-368", "title-197")
	if err := item.MoveTo(AccrualPolicyStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualPolicyStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualPolicyRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualPolicy("code-368", "title-197")
	item.Status = AccrualPolicyStatusClosed
	if err := item.MoveTo(AccrualPolicyStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
