package slot

import (
	"testing"
)

func TestReconciliationPolicyStartsInIdle(t *testing.T) {
	item := NewReconciliationPolicy("code-302", "label-467")
	if got, want := item.Status, ReconciliationPolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationPolicyMovesToReady(t *testing.T) {
	item := NewReconciliationPolicy("code-302", "label-467")
	if err := item.MoveTo(ReconciliationPolicyStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationPolicyStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationPolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewReconciliationPolicy("code-302", "label-467")
	item.Status = ReconciliationPolicyStatusStopped
	if err := item.MoveTo(ReconciliationPolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
