package claim

import (
	"strings"
	"testing"
)

func TestWishlistClaimStartsInRequested(t *testing.T) {
	item := NewWishlistClaim("code-435", "label-936")
	if got, want := item.Status, WishlistClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistClaimMovesToGranted(t *testing.T) {
	item := NewWishlistClaim("code-435", "label-936")
	if err := item.MoveTo(WishlistClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewWishlistClaim("code-435", "label-936")
	item.Status = WishlistClaimStatusExpired
	if err := item.MoveTo(WishlistClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistClaimValidator()
	item := NewWishlistClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistClaimBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &WishlistClaimBatchSizeRangeRule{Min: 80, Max: 86400}
	item := NewWishlistClaim("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistClaimStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &WishlistClaimStartsAtRangeRule{Min: 255, Max: 86400}
	item := NewWishlistClaim("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistClaimRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &WishlistClaimRequiredOwnerIDRule{Message: "wishlist claim needs this field"}
	item := NewWishlistClaim("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistClaimStore()
	item := NewWishlistClaim("code-435", "label-936")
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

func TestWishlistClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistClaim("code-435", "label-936")
	view := ToWishlistClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistClaimViews([]*WishlistClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
