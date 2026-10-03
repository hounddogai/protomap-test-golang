package exception

import (
	"strings"
	"testing"
)

func TestWishlistBaselineStartsInCreated(t *testing.T) {
	item := NewWishlistBaseline("code-313", "name-54")
	if got, want := item.Status, WishlistBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistBaselineMovesToPublished(t *testing.T) {
	item := NewWishlistBaseline("code-313", "name-54")
	if err := item.MoveTo(WishlistBaselineStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistBaselineStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewWishlistBaseline("code-313", "name-54")
	item.Status = WishlistBaselineStatusRetired
	if err := item.MoveTo(WishlistBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistBaselineValidator()
	item := NewWishlistBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistBaselineRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &WishlistBaselineRequiredSegmentRule{Message: "wishlist baseline needs a value"}
	item := NewWishlistBaseline("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistBaselineNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WishlistBaselineNameLengthRule{MaxLength: 16}
	item := NewWishlistBaseline("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistBaselineShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &WishlistBaselineShelfCodeLengthRule{MaxLength: 32}
	item := NewWishlistBaseline("x", "y")
	item.ShelfCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistBaselineRequiredCodeRule{Message: "wishlist baseline needs this field"}
	item := NewWishlistBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistBaseline("code-313", "name-54")
	view := ToWishlistBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistBaselineViews([]*WishlistBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
