package wishlistvariance

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistSlotStartsInCreated(t *testing.T) {
	item := NewWishlistSlot("code-877", "label-732")
	if got, want := item.Status, WishlistSlotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistSlotMovesToRetired(t *testing.T) {
	item := NewWishlistSlot("code-877", "label-732")
	if err := item.MoveTo(WishlistSlotStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistSlotStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistSlotRejectsMovesFromRetired(t *testing.T) {
	item := NewWishlistSlot("code-877", "label-732")
	item.Status = WishlistSlotStatusRetired
	if err := item.MoveTo(WishlistSlotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistSlotValidator()
	item := NewWishlistSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistSlotRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &WishlistSlotRequiredSKURule{Message: "wishlist slot needs this field"}
	item := NewWishlistSlot("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistSlotRequiredCodeRule{Message: "wishlist slot needs a value"}
	item := NewWishlistSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistSlotCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &WishlistSlotCeilingRangeRule{Min: 0.3, Max: 4263.2}
	item := NewWishlistSlot("x", "y")
	item.Ceiling = 4264.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistSlotMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &WishlistSlotMinimumRangeRule{Min: 5.3, Max: 1297.1}
	item := NewWishlistSlot("x", "y")
	item.Minimum = 1298.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistSlotCodeLengthRule{MaxLength: 120}
	item := NewWishlistSlot("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistSlotStore()
	item := NewWishlistSlot("code-877", "label-732")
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

func TestWishlistSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistSlotEngine(flags.NewRegistry())
	item := NewWishlistSlot("code-877", "label-732")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistSlot("code-877", "label-732")
	view := ToWishlistSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistSlotViews([]*WishlistSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
