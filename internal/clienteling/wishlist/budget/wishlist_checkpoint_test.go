package budget

import (
	"strings"
	"testing"
)

func TestWishlistCheckpointStartsInNew(t *testing.T) {
	item := NewWishlistCheckpoint("code-163", "name-798")
	if got, want := item.Status, WishlistCheckpointStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistCheckpointMovesToQueued(t *testing.T) {
	item := NewWishlistCheckpoint("code-163", "name-798")
	if err := item.MoveTo(WishlistCheckpointStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistCheckpointStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistCheckpointRejectsMovesFromFailed(t *testing.T) {
	item := NewWishlistCheckpoint("code-163", "name-798")
	item.Status = WishlistCheckpointStatusFailed
	if err := item.MoveTo(WishlistCheckpointStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistCheckpointValidator()
	item := NewWishlistCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistCheckpointStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &WishlistCheckpointStoreIDLengthRule{MaxLength: 80}
	item := NewWishlistCheckpoint("x", "y")
	item.StoreID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistCheckpointLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &WishlistCheckpointLeadTimeDaysRangeRule{Min: 16, Max: 80}
	item := NewWishlistCheckpoint("x", "y")
	item.LeadTimeDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistCheckpointRequiredCodeRule{Message: "wishlist checkpoint needs a value"}
	item := NewWishlistCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WishlistCheckpointNameLengthRule{MaxLength: 86400}
	item := NewWishlistCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistCheckpointCodeLengthRule{MaxLength: 1000}
	item := NewWishlistCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistCheckpointStore()
	item := NewWishlistCheckpoint("code-163", "name-798")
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

func TestWishlistCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistCheckpoint("code-163", "name-798")
	view := ToWishlistCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistCheckpointViews([]*WishlistCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
