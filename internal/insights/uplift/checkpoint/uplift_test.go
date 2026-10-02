package checkpoint

import (
	"testing"
)

func TestUpliftPolicyStartsInNew(t *testing.T) {
	item := NewUpliftPolicy("code-588", "label-768")
	if got, want := item.Status, UpliftPolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftPolicyMovesToFailed(t *testing.T) {
	item := NewUpliftPolicy("code-588", "label-768")
	if err := item.MoveTo(UpliftPolicyStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftPolicyStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftPolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewUpliftPolicy("code-588", "label-768")
	item.Status = UpliftPolicyStatusFailed
	if err := item.MoveTo(UpliftPolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
