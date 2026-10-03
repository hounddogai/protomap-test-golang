package recorditem

import (
	"testing"
)

func TestRangeReviewAllocationStartsInProposed(t *testing.T) {
	item := NewRangeReviewAllocation("code-498", "name-966")
	if got, want := item.Status, RangeReviewAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewAllocationMovesToWithdrawn(t *testing.T) {
	item := NewRangeReviewAllocation("code-498", "name-966")
	if err := item.MoveTo(RangeReviewAllocationStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewAllocationStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewAllocation("code-498", "name-966")
	item.Status = RangeReviewAllocationStatusWithdrawn
	if err := item.MoveTo(RangeReviewAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}
