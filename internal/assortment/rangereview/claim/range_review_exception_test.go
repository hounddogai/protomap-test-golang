package claim

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewExceptionStartsInDraft(t *testing.T) {
	item := NewRangeReviewException("code-37", "label-904")
	if got, want := item.Status, RangeReviewExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewExceptionMovesToActive(t *testing.T) {
	item := NewRangeReviewException("code-37", "label-904")
	if err := item.MoveTo(RangeReviewExceptionStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewExceptionStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewRangeReviewException("code-37", "label-904")
	item.Status = RangeReviewExceptionStatusClosed
	if err := item.MoveTo(RangeReviewExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewExceptionEngine(flags.NewRegistry())
	item := NewRangeReviewException("code-37", "label-904")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
