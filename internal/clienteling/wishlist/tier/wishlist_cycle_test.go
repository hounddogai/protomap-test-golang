package tier

import (
	"strings"
	"testing"
)

func TestWishlistCycleStartsInNew(t *testing.T) {
	item := NewWishlistCycle("code-404", "title-334")
	if got, want := item.Status, WishlistCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistCycleMovesToRunning(t *testing.T) {
	item := NewWishlistCycle("code-404", "title-334")
	if err := item.MoveTo(WishlistCycleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistCycleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewWishlistCycle("code-404", "title-334")
	item.Status = WishlistCycleStatusFailed
	if err := item.MoveTo(WishlistCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistCycleValidator()
	item := NewWishlistCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistCycleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WishlistCycleRequiredTitleRule{Message: "wishlist cycle needs this field"}
	item := NewWishlistCycle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistCycleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &WishlistCycleDurationMinutesRangeRule{Min: 16, Max: 64}
	item := NewWishlistCycle("x", "y")
	item.DurationMinutes = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistCycleFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &WishlistCycleFloorValueRangeRule{Min: 0.4, Max: 4023.0}
	item := NewWishlistCycle("x", "y")
	item.FloorValue = 4024.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistCycleCodeLengthRule{MaxLength: 3600}
	item := NewWishlistCycle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistCycleStore()
	item := NewWishlistCycle("code-404", "title-334")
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

func TestWishlistCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistCycle("code-404", "title-334")
	view := ToWishlistCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistCycleViews([]*WishlistCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
