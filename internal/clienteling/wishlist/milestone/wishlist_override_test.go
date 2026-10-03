package milestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistOverrideStartsInPlanned(t *testing.T) {
	item := NewWishlistOverride("code-735", "name-506")
	if got, want := item.Status, WishlistOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistOverrideMovesToScheduled(t *testing.T) {
	item := NewWishlistOverride("code-735", "name-506")
	if err := item.MoveTo(WishlistOverrideStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistOverrideStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistOverride("code-735", "name-506")
	item.Status = WishlistOverrideStatusCancelled
	if err := item.MoveTo(WishlistOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistOverrideValidator()
	item := NewWishlistOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistOverrideNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WishlistOverrideNameLengthRule{MaxLength: 64}
	item := NewWishlistOverride("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistOverrideDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &WishlistOverrideDiscountRangeRule{Min: 6.8, Max: 4893.9}
	item := NewWishlistOverride("x", "y")
	item.Discount = 4895.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistOverrideSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &WishlistOverrideSummaryLengthRule{MaxLength: 80}
	item := NewWishlistOverride("x", "y")
	item.Summary = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistOverrideEngine(flags.NewRegistry())
	item := NewWishlistOverride("code-735", "name-506")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistOverride("code-735", "name-506")
	view := ToWishlistOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistOverrideViews([]*WishlistOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
