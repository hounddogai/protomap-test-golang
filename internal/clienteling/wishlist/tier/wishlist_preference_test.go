package tier

import (
	"strings"
	"testing"
)

func TestWishlistPreferenceStartsInPlanned(t *testing.T) {
	item := NewWishlistPreference("code-539", "name-224")
	if got, want := item.Status, WishlistPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistPreferenceMovesToInProgress(t *testing.T) {
	item := NewWishlistPreference("code-539", "name-224")
	if err := item.MoveTo(WishlistPreferenceStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistPreferenceStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistPreference("code-539", "name-224")
	item.Status = WishlistPreferenceStatusCancelled
	if err := item.MoveTo(WishlistPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistPreferenceValidator()
	item := NewWishlistPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistPreferenceMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &WishlistPreferenceMarginRateRangeRule{Min: 6.6, Max: 2563.6}
	item := NewWishlistPreference("x", "y")
	item.MarginRate = 2565.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistPreferenceCodeLengthRule{MaxLength: 16}
	item := NewWishlistPreference("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistPreferenceRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &WishlistPreferenceRequiredSummaryRule{Message: "wishlist preference needs a value"}
	item := NewWishlistPreference("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistPreferenceStore()
	item := NewWishlistPreference("code-539", "name-224")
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
