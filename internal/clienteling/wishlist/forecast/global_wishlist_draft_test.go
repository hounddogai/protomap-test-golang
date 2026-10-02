package forecast

import (
	"testing"
)

func TestGlobalWishlistDraftStartsInRequested(t *testing.T) {
	item := NewGlobalWishlistDraft("code-567", "label-611")
	if got, want := item.Status, GlobalWishlistDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalWishlistDraftMovesToRevoked(t *testing.T) {
	item := NewGlobalWishlistDraft("code-567", "label-611")
	if err := item.MoveTo(GlobalWishlistDraftStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalWishlistDraftStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalWishlistDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewGlobalWishlistDraft("code-567", "label-611")
	item.Status = GlobalWishlistDraftStatusExpired
	if err := item.MoveTo(GlobalWishlistDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalWishlistDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalWishlistDraftEngine()
	item := NewGlobalWishlistDraft("code-567", "label-611")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
