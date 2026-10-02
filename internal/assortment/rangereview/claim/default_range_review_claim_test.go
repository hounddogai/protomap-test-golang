package claim

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultRangeReviewClaimStartsInCreated(t *testing.T) {
	item := NewDefaultRangeReviewClaim("code-708", "title-298")
	if got, want := item.Status, DefaultRangeReviewClaimStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultRangeReviewClaimMovesToPublished(t *testing.T) {
	item := NewDefaultRangeReviewClaim("code-708", "title-298")
	if err := item.MoveTo(DefaultRangeReviewClaimStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultRangeReviewClaimStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewClaimRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultRangeReviewClaim("code-708", "title-298")
	item.Status = DefaultRangeReviewClaimStatusRetired
	if err := item.MoveTo(DefaultRangeReviewClaimStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultRangeReviewClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultRangeReviewClaimStore()
	item := NewDefaultRangeReviewClaim("code-708", "title-298")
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

func TestDefaultRangeReviewClaimEngineExtraKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultRangeReviewClaimEngine(flags.NewRegistry())
	item := NewDefaultRangeReviewClaim("code-708", "title-298")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
