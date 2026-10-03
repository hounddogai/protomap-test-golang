package policy

import (
	"testing"
)

func TestDelistingPolicyStartsInPlanned(t *testing.T) {
	item := NewDelistingPolicy("code-807", "title-267")
	if got, want := item.Status, DelistingPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingPolicyMovesToCancelled(t *testing.T) {
	item := NewDelistingPolicy("code-807", "title-267")
	if err := item.MoveTo(DelistingPolicyStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingPolicyStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewDelistingPolicy("code-807", "title-267")
	item.Status = DelistingPolicyStatusCancelled
	if err := item.MoveTo(DelistingPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
