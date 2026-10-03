package overrideitem

import (
	"testing"
)

func TestAdaptiveRangeReviewPolicyStartsInDraft(t *testing.T) {
	item := NewAdaptiveRangeReviewPolicy("code-92", "title-890")
	if got, want := item.Status, AdaptiveRangeReviewPolicyStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveRangeReviewPolicyMovesToClosed(t *testing.T) {
	item := NewAdaptiveRangeReviewPolicy("code-92", "title-890")
	if err := item.MoveTo(AdaptiveRangeReviewPolicyStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveRangeReviewPolicyStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewPolicyRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveRangeReviewPolicy("code-92", "title-890")
	item.Status = AdaptiveRangeReviewPolicyStatusClosed
	if err := item.MoveTo(AdaptiveRangeReviewPolicyStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
