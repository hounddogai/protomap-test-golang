package overrideitem

import (
	"testing"
)

func TestDisputePolicyStartsInRequested(t *testing.T) {
	item := NewDisputePolicy("code-86", "name-418")
	if got, want := item.Status, DisputePolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputePolicyMovesToGranted(t *testing.T) {
	item := NewDisputePolicy("code-86", "name-418")
	if err := item.MoveTo(DisputePolicyStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputePolicyStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputePolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewDisputePolicy("code-86", "name-418")
	item.Status = DisputePolicyStatusExpired
	if err := item.MoveTo(DisputePolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
