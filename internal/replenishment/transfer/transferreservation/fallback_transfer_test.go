package transferreservation

import (
	"testing"
)

func TestFallbackTransferPolicyStartsInIdle(t *testing.T) {
	item := NewFallbackTransferPolicy("code-952", "label-903")
	if got, want := item.Status, FallbackTransferPolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackTransferPolicyMovesToStopped(t *testing.T) {
	item := NewFallbackTransferPolicy("code-952", "label-903")
	if err := item.MoveTo(FallbackTransferPolicyStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackTransferPolicyStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackTransferPolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewFallbackTransferPolicy("code-952", "label-903")
	item.Status = FallbackTransferPolicyStatusStopped
	if err := item.MoveTo(FallbackTransferPolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
