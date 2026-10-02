package policy

import (
	"testing"
)

func TestFeePolicyStartsInIdle(t *testing.T) {
	item := NewFeePolicy("code-35", "name-938")
	if got, want := item.Status, FeePolicyStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeePolicyMovesToWarming(t *testing.T) {
	item := NewFeePolicy("code-35", "name-938")
	if err := item.MoveTo(FeePolicyStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeePolicyStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeePolicyRejectsMovesFromStopped(t *testing.T) {
	item := NewFeePolicy("code-35", "name-938")
	item.Status = FeePolicyStatusStopped
	if err := item.MoveTo(FeePolicyStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
