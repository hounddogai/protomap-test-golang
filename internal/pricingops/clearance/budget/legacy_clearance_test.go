package budget

import (
	"testing"
)

func TestLegacyClearancePolicyStartsInNew(t *testing.T) {
	item := NewLegacyClearancePolicy("code-709", "title-79")
	if got, want := item.Status, LegacyClearancePolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyClearancePolicyMovesToRunning(t *testing.T) {
	item := NewLegacyClearancePolicy("code-709", "title-79")
	if err := item.MoveTo(LegacyClearancePolicyStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyClearancePolicyStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyClearancePolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewLegacyClearancePolicy("code-709", "title-79")
	item.Status = LegacyClearancePolicyStatusFailed
	if err := item.MoveTo(LegacyClearancePolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
