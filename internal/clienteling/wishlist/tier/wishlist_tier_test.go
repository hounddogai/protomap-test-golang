package tier

import (
	"strings"
	"testing"
)

func TestWishlistTierStartsInNew(t *testing.T) {
	item := NewWishlistTier("code-435", "title-597")
	if got, want := item.Status, WishlistTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistTierMovesToQueued(t *testing.T) {
	item := NewWishlistTier("code-435", "title-597")
	if err := item.MoveTo(WishlistTierStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistTierStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistTierRejectsMovesFromFailed(t *testing.T) {
	item := NewWishlistTier("code-435", "title-597")
	item.Status = WishlistTierStatusFailed
	if err := item.MoveTo(WishlistTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWishlistTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistTierStore()
	item := NewWishlistTier("code-435", "title-597")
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

func TestWishlistTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistTierEngine()
	item := NewWishlistTier("code-435", "title-597")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistTier("code-435", "title-597")
	view := ToWishlistTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistTierViews([]*WishlistTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
