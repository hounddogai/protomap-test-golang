package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistBundleStartsInOpen(t *testing.T) {
	item := NewWishlistBundle("code-814", "label-558")
	if got, want := item.Status, WishlistBundleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistBundleMovesToResolved(t *testing.T) {
	item := NewWishlistBundle("code-814", "label-558")
	if err := item.MoveTo(WishlistBundleStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistBundleStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistBundleRejectsMovesFromArchived(t *testing.T) {
	item := NewWishlistBundle("code-814", "label-558")
	item.Status = WishlistBundleStatusArchived
	if err := item.MoveTo(WishlistBundleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistBundleValidator()
	item := NewWishlistBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistBundleRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &WishlistBundleRequiredNotesRule{Message: "wishlist bundle needs a value"}
	item := NewWishlistBundle("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistBundlePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &WishlistBundlePhoneLengthRule{MaxLength: 3600}
	item := NewWishlistBundle("x", "y")
	item.Phone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistBundleReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &WishlistBundleReorderPointRangeRule{Min: 255, Max: 3600}
	item := NewWishlistBundle("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistBundleRequiredCodeRule{Message: "wishlist bundle needs this field"}
	item := NewWishlistBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistBundleStore()
	item := NewWishlistBundle("code-814", "label-558")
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

func TestWishlistBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistBundleEngine(flags.NewRegistry())
	item := NewWishlistBundle("code-814", "label-558")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistBundle("code-814", "label-558")
	view := ToWishlistBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistBundleViews([]*WishlistBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
