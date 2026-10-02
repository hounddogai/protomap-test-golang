package plan

import (
	"strings"
	"testing"
)

func TestRegionalShrinkReviewStartsInDraft(t *testing.T) {
	item := NewRegionalShrinkReview("code-6", "label-381")
	if got, want := item.Status, RegionalShrinkReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalShrinkReviewMovesToActive(t *testing.T) {
	item := NewRegionalShrinkReview("code-6", "label-381")
	if err := item.MoveTo(RegionalShrinkReviewStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalShrinkReviewStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalShrinkReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalShrinkReview("code-6", "label-381")
	item.Status = RegionalShrinkReviewStatusClosed
	if err := item.MoveTo(RegionalShrinkReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalShrinkReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalShrinkReview("code-6", "label-381")
	view := ToRegionalShrinkReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalShrinkReviewViews([]*RegionalShrinkReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
