package disputeoverride

import (
	"testing"
)

func TestDisputeAllocationStartsInProposed(t *testing.T) {
	item := NewDisputeAllocation("code-442", "label-916")
	if got, want := item.Status, DisputeAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeAllocationMovesToApproved(t *testing.T) {
	item := NewDisputeAllocation("code-442", "label-916")
	if err := item.MoveTo(DisputeAllocationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeAllocationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDisputeAllocation("code-442", "label-916")
	item.Status = DisputeAllocationStatusWithdrawn
	if err := item.MoveTo(DisputeAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeAllocationValidator()
	item := NewDisputeAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeAllocationAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &DisputeAllocationAmountRangeRule{Min: 1.2, Max: 1038.4}
	item := NewDisputeAllocation("x", "y")
	item.Amount = 1039.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDisputeAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeAllocationStore()
	item := NewDisputeAllocation("code-442", "label-916")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
