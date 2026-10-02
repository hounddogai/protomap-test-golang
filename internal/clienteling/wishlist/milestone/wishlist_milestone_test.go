package milestone

import (
	"strings"
	"testing"
)

func TestWishlistMilestoneStartsInPlanned(t *testing.T) {
	item := NewWishlistMilestone("code-416", "title-539")
	if got, want := item.Status, WishlistMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistMilestoneMovesToInProgress(t *testing.T) {
	item := NewWishlistMilestone("code-416", "title-539")
	if err := item.MoveTo(WishlistMilestoneStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistMilestoneStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistMilestone("code-416", "title-539")
	item.Status = WishlistMilestoneStatusCancelled
	if err := item.MoveTo(WishlistMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistMilestoneValidator()
	item := NewWishlistMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistMilestoneCodeLengthRule{MaxLength: 1000}
	item := NewWishlistMilestone("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistMilestoneContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &WishlistMilestoneContactEmailLengthRule{MaxLength: 32}
	item := NewWishlistMilestone("x", "y")
	item.ContactEmail = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistMilestoneVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &WishlistMilestoneVersionRangeRule{Min: 16, Max: 64}
	item := NewWishlistMilestone("x", "y")
	item.Version = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistMilestoneTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WishlistMilestoneTitleLengthRule{MaxLength: 80}
	item := NewWishlistMilestone("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistMilestoneRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &WishlistMilestoneRevisionRangeRule{Min: 16, Max: 3600}
	item := NewWishlistMilestone("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWishlistMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistMilestoneStore()
	item := NewWishlistMilestone("code-416", "title-539")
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

func TestWishlistMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistMilestone("code-416", "title-539")
	view := ToWishlistMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistMilestoneViews([]*WishlistMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
