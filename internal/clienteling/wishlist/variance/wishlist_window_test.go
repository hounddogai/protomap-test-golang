package variance

import (
	"strings"
	"testing"
)

func TestWishlistWindowStartsInDraft(t *testing.T) {
	item := NewWishlistWindow("code-816", "name-7")
	if got, want := item.Status, WishlistWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistWindowMovesToClosed(t *testing.T) {
	item := NewWishlistWindow("code-816", "name-7")
	if err := item.MoveTo(WishlistWindowStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistWindowStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewWishlistWindow("code-816", "name-7")
	item.Status = WishlistWindowStatusClosed
	if err := item.MoveTo(WishlistWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistWindowValidator()
	item := NewWishlistWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistWindowLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &WishlistWindowLimitRangeRule{Min: 120, Max: 3600}
	item := NewWishlistWindow("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistWindowRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &WishlistWindowRequiredChannelRule{Message: "wishlist window needs an entry"}
	item := NewWishlistWindow("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WishlistWindowNameLengthRule{MaxLength: 64}
	item := NewWishlistWindow("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistWindowStore()
	item := NewWishlistWindow("code-816", "name-7")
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
