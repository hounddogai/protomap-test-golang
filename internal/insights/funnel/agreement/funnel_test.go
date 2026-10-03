package agreement

import (
	"testing"
)

func TestFunnelPolicyStartsInNew(t *testing.T) {
	item := NewFunnelPolicy("code-547", "label-99")
	if got, want := item.Status, FunnelPolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelPolicyMovesToDone(t *testing.T) {
	item := NewFunnelPolicy("code-547", "label-99")
	if err := item.MoveTo(FunnelPolicyStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelPolicyStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelPolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewFunnelPolicy("code-547", "label-99")
	item.Status = FunnelPolicyStatusFailed
	if err := item.MoveTo(FunnelPolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
