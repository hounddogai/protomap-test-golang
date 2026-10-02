package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierReviewStartsInIdle(t *testing.T) {
	item := NewSellerTierReview("code-395", "title-823")
	if got, want := item.Status, SellerTierReviewStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierReviewMovesToWarming(t *testing.T) {
	item := NewSellerTierReview("code-395", "title-823")
	if err := item.MoveTo(SellerTierReviewStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierReviewStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierReviewRejectsMovesFromStopped(t *testing.T) {
	item := NewSellerTierReview("code-395", "title-823")
	item.Status = SellerTierReviewStatusStopped
	if err := item.MoveTo(SellerTierReviewStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierReviewStore()
	item := NewSellerTierReview("code-395", "title-823")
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

func TestSellerTierReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierReviewEngine(flags.NewRegistry())
	item := NewSellerTierReview("code-395", "title-823")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierReview("code-395", "title-823")
	view := ToSellerTierReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierReviewViews([]*SellerTierReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
