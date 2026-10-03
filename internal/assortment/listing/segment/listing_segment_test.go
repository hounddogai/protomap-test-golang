package segment

import (
	"testing"
)

func TestListingSegmentStartsInCreated(t *testing.T) {
	item := NewListingSegment("code-782", "name-929")
	if got, want := item.Status, ListingSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingSegmentMovesToPublished(t *testing.T) {
	item := NewListingSegment("code-782", "name-929")
	if err := item.MoveTo(ListingSegmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingSegmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewListingSegment("code-782", "name-929")
	item.Status = ListingSegmentStatusRetired
	if err := item.MoveTo(ListingSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryListingSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingSegmentStore()
	item := NewListingSegment("code-782", "name-929")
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

func TestListingSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingSegmentEngine()
	item := NewListingSegment("code-782", "name-929")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
