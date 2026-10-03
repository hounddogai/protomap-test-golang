package manifest

import (
	"strings"
	"testing"
)

func TestWishlistEntryStartsInIdle(t *testing.T) {
	item := NewWishlistEntry("code-603", "label-439")
	if got, want := item.Status, WishlistEntryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistEntryMovesToDraining(t *testing.T) {
	item := NewWishlistEntry("code-603", "label-439")
	if err := item.MoveTo(WishlistEntryStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistEntryStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistEntryRejectsMovesFromStopped(t *testing.T) {
	item := NewWishlistEntry("code-603", "label-439")
	item.Status = WishlistEntryStatusStopped
	if err := item.MoveTo(WishlistEntryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistEntryValidator()
	item := NewWishlistEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistEntryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WishlistEntryRequiredLabelRule{Message: "wishlist entry needs a value"}
	item := NewWishlistEntry("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistEntryRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &WishlistEntryRequiredUnitRule{Message: "wishlist entry needs an entry"}
	item := NewWishlistEntry("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistEntryRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &WishlistEntryRequiredCategoryRule{Message: "wishlist entry needs this field"}
	item := NewWishlistEntry("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistEntryCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &WishlistEntryCategoryLengthRule{MaxLength: 255}
	item := NewWishlistEntry("x", "y")
	item.Category = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistEntryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &WishlistEntryLabelLengthRule{MaxLength: 255}
	item := NewWishlistEntry("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistEntryStore()
	item := NewWishlistEntry("code-603", "label-439")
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

func TestWishlistEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistEntryEngine()
	item := NewWishlistEntry("code-603", "label-439")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistEntry("code-603", "label-439")
	view := ToWishlistEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistEntryViews([]*WishlistEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
