package planogrampolicy

import (
	"testing"
)

func TestRollingPlanogramPolicyStartsInNew(t *testing.T) {
	item := NewRollingPlanogramPolicy("code-83", "name-9")
	if got, want := item.Status, RollingPlanogramPolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingPlanogramPolicyMovesToQueued(t *testing.T) {
	item := NewRollingPlanogramPolicy("code-83", "name-9")
	if err := item.MoveTo(RollingPlanogramPolicyStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingPlanogramPolicyStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingPlanogramPolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingPlanogramPolicy("code-83", "name-9")
	item.Status = RollingPlanogramPolicyStatusFailed
	if err := item.MoveTo(RollingPlanogramPolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
