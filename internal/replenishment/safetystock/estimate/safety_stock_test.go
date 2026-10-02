package estimate

import (
	"testing"
)

func TestSafetyStockPolicyStartsInOpen(t *testing.T) {
	item := NewSafetyStockPolicy("code-61", "label-173")
	if got, want := item.Status, SafetyStockPolicyStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockPolicyMovesToInReview(t *testing.T) {
	item := NewSafetyStockPolicy("code-61", "label-173")
	if err := item.MoveTo(SafetyStockPolicyStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockPolicyStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockPolicyRejectsMovesFromArchived(t *testing.T) {
	item := NewSafetyStockPolicy("code-61", "label-173")
	item.Status = SafetyStockPolicyStatusArchived
	if err := item.MoveTo(SafetyStockPolicyStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}
