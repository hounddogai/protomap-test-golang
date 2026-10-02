package clearancepolicy

import (
	"testing"
)

func TestManualClearancePolicyStartsInRequested(t *testing.T) {
	item := NewManualClearancePolicy("code-382", "title-988")
	if got, want := item.Status, ManualClearancePolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualClearancePolicyMovesToGranted(t *testing.T) {
	item := NewManualClearancePolicy("code-382", "title-988")
	if err := item.MoveTo(ManualClearancePolicyStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualClearancePolicyStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualClearancePolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewManualClearancePolicy("code-382", "title-988")
	item.Status = ManualClearancePolicyStatusExpired
	if err := item.MoveTo(ManualClearancePolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
