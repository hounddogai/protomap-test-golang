package policy

import (
	"testing"
)

func TestPlanogramPolicyStartsInRequested(t *testing.T) {
	item := NewPlanogramPolicy("code-306", "title-639")
	if got, want := item.Status, PlanogramPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramPolicyMovesToGranted(t *testing.T) {
	item := NewPlanogramPolicy("code-306", "title-639")
	if err := item.MoveTo(PlanogramPolicyStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramPolicyStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramPolicy("code-306", "title-639")
	item.Status = PlanogramPolicyStatusExpired
	if err := item.MoveTo(PlanogramPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
