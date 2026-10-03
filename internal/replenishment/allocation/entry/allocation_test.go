package entry

import (
	"testing"
)

func TestAllocationPolicyStartsInRequested(t *testing.T) {
	item := NewAllocationPolicy("code-37", "title-492")
	if got, want := item.Status, AllocationPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationPolicyMovesToExpired(t *testing.T) {
	item := NewAllocationPolicy("code-37", "title-492")
	if err := item.MoveTo(AllocationPolicyStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationPolicyStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewAllocationPolicy("code-37", "title-492")
	item.Status = AllocationPolicyStatusExpired
	if err := item.MoveTo(AllocationPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
