package batch

import (
	"testing"
)

func TestPrimaryRangeReviewBudgetStartsInDraft(t *testing.T) {
	item := NewPrimaryRangeReviewBudget("code-286", "label-149")
	if got, want := item.Status, PrimaryRangeReviewBudgetStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryRangeReviewBudgetMovesToPending(t *testing.T) {
	item := NewPrimaryRangeReviewBudget("code-286", "label-149")
	if err := item.MoveTo(PrimaryRangeReviewBudgetStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryRangeReviewBudgetStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryRangeReviewBudgetRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryRangeReviewBudget("code-286", "label-149")
	item.Status = PrimaryRangeReviewBudgetStatusClosed
	if err := item.MoveTo(PrimaryRangeReviewBudgetStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
