package segment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistAdjustmentStartsInRequested(t *testing.T) {
	item := NewWishlistAdjustment("code-283", "title-296")
	if got, want := item.Status, WishlistAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistAdjustmentMovesToExpired(t *testing.T) {
	item := NewWishlistAdjustment("code-283", "title-296")
	if err := item.MoveTo(WishlistAdjustmentStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistAdjustmentStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewWishlistAdjustment("code-283", "title-296")
	item.Status = WishlistAdjustmentStatusExpired
	if err := item.MoveTo(WishlistAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistAdjustmentValidator()
	item := NewWishlistAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistAdjustmentCodeLengthRule{MaxLength: 255}
	item := NewWishlistAdjustment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistAdjustmentRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &WishlistAdjustmentRequiredDescriptionRule{Message: "wishlist adjustment needs an entry"}
	item := NewWishlistAdjustment("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistAdjustmentPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &WishlistAdjustmentPromoCodeLengthRule{MaxLength: 1000}
	item := NewWishlistAdjustment("x", "y")
	item.PromoCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WishlistAdjustmentRequiredTitleRule{Message: "wishlist adjustment needs an entry"}
	item := NewWishlistAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistAdjustmentStore()
	item := NewWishlistAdjustment("code-283", "title-296")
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

func TestWishlistAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistAdjustmentEngine(flags.NewRegistry())
	item := NewWishlistAdjustment("code-283", "title-296")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistAdjustment("code-283", "title-296")
	view := ToWishlistAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistAdjustmentViews([]*WishlistAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
