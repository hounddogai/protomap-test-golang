package checkpoint

import (
	"testing"
)

func TestPromoPlanPolicyStartsInNew(t *testing.T) {
	item := NewPromoPlanPolicy("code-515", "label-192")
	if got, want := item.Status, PromoPlanPolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanPolicyMovesToFailed(t *testing.T) {
	item := NewPromoPlanPolicy("code-515", "label-192")
	if err := item.MoveTo(PromoPlanPolicyStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanPolicyStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanPolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewPromoPlanPolicy("code-515", "label-192")
	item.Status = PromoPlanPolicyStatusFailed
	if err := item.MoveTo(PromoPlanPolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
