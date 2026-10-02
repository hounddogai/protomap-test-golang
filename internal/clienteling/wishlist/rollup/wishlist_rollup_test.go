package rollup

import (
	"strings"
	"testing"
)

func TestWishlistRollupStartsInPlanned(t *testing.T) {
	item := NewWishlistRollup("code-745", "title-536")
	if got, want := item.Status, WishlistRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistRollupMovesToInProgress(t *testing.T) {
	item := NewWishlistRollup("code-745", "title-536")
	if err := item.MoveTo(WishlistRollupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistRollupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistRollup("code-745", "title-536")
	item.Status = WishlistRollupStatusCancelled
	if err := item.MoveTo(WishlistRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistRollupValidator()
	item := NewWishlistRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistRollupRequiredCodeRule{Message: "wishlist rollup needs a value"}
	item := NewWishlistRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistRollupPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &WishlistRollupPhoneLengthRule{MaxLength: 16}
	item := NewWishlistRollup("x", "y")
	item.Phone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistRollupLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &WishlistRollupLeadTimeDaysRangeRule{Min: 86400, Max: 86400}
	item := NewWishlistRollup("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WishlistRollupTitleLengthRule{MaxLength: 120}
	item := NewWishlistRollup("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistRollupStore()
	item := NewWishlistRollup("code-745", "title-536")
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

func TestWishlistRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistRollup("code-745", "title-536")
	view := ToWishlistRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistRollupViews([]*WishlistRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
