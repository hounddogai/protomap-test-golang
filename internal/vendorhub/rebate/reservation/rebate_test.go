package reservation

import (
	"testing"
)

func TestRebatePolicyStartsInCreated(t *testing.T) {
	item := NewRebatePolicy("code-479", "title-844")
	if got, want := item.Status, RebatePolicyStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebatePolicyMovesToValidated(t *testing.T) {
	item := NewRebatePolicy("code-479", "title-844")
	if err := item.MoveTo(RebatePolicyStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebatePolicyStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebatePolicyRejectsMovesFromRetired(t *testing.T) {
	item := NewRebatePolicy("code-479", "title-844")
	item.Status = RebatePolicyStatusRetired
	if err := item.MoveTo(RebatePolicyStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}
