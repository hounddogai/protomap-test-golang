package forecast

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleReviewStartsInDraft(t *testing.T) {
	item := NewEndlessAisleReview("code-101", "name-943")
	if got, want := item.Status, EndlessAisleReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleReviewMovesToSuspended(t *testing.T) {
	item := NewEndlessAisleReview("code-101", "name-943")
	if err := item.MoveTo(EndlessAisleReviewStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleReviewStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewEndlessAisleReview("code-101", "name-943")
	item.Status = EndlessAisleReviewStatusClosed
	if err := item.MoveTo(EndlessAisleReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryEndlessAisleReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleReviewStore()
	item := NewEndlessAisleReview("code-101", "name-943")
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

func TestEndlessAisleReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleReviewEngine(flags.NewRegistry())
	item := NewEndlessAisleReview("code-101", "name-943")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
