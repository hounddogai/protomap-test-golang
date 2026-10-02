package reservation

import (
	"testing"
)

func TestTransferPolicyStartsInIdle(t *testing.T) {
	item := NewTransferPolicy("code-583", "title-369")
	if got, want := item.Status, TransferPolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferPolicyMovesToReady(t *testing.T) {
	item := NewTransferPolicy("code-583", "title-369")
	if err := item.MoveTo(TransferPolicyStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferPolicyStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferPolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewTransferPolicy("code-583", "title-369")
	item.Status = TransferPolicyStatusStopped
	if err := item.MoveTo(TransferPolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
