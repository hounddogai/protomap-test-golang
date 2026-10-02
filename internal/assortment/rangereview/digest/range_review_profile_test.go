package digest

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewProfileStartsInIdle(t *testing.T) {
	item := NewRangeReviewProfile("code-259", "title-377")
	if got, want := item.Status, RangeReviewProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewProfileMovesToWarming(t *testing.T) {
	item := NewRangeReviewProfile("code-259", "title-377")
	if err := item.MoveTo(RangeReviewProfileStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewProfileStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewRangeReviewProfile("code-259", "title-377")
	item.Status = RangeReviewProfileStatusStopped
	if err := item.MoveTo(RangeReviewProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRangeReviewProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewProfileStore()
	item := NewRangeReviewProfile("code-259", "title-377")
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

func TestRangeReviewProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewProfileEngine(flags.NewRegistry())
	item := NewRangeReviewProfile("code-259", "title-377")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
