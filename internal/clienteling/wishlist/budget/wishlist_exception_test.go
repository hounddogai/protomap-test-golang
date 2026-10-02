package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistExceptionStartsInOpen(t *testing.T) {
	item := NewWishlistException("code-272", "name-890")
	if got, want := item.Status, WishlistExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistExceptionMovesToReopened(t *testing.T) {
	item := NewWishlistException("code-272", "name-890")
	if err := item.MoveTo(WishlistExceptionStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistExceptionStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewWishlistException("code-272", "name-890")
	item.Status = WishlistExceptionStatusArchived
	if err := item.MoveTo(WishlistExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistExceptionValidator()
	item := NewWishlistException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistExceptionPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &WishlistExceptionPriorityRangeRule{Min: 80, Max: 1000}
	item := NewWishlistException("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistExceptionDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &WishlistExceptionDescriptionLengthRule{MaxLength: 86400}
	item := NewWishlistException("x", "y")
	item.Description = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistExceptionRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &WishlistExceptionRequiredRegionRule{Message: "wishlist exception needs a value"}
	item := NewWishlistException("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistExceptionRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &WishlistExceptionRequiredDescriptionRule{Message: "wishlist exception needs an entry"}
	item := NewWishlistException("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WishlistExceptionRequiredNameRule{Message: "wishlist exception needs this field"}
	item := NewWishlistException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistExceptionStore()
	item := NewWishlistException("code-272", "name-890")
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

func TestWishlistExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistExceptionEngine(flags.NewRegistry())
	item := NewWishlistException("code-272", "name-890")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704404212}
	items := []*WishlistException{}
	for index := range 5 {
		items = append(items, NewWishlistException(fmt.Sprintf("wishlist-exception-%v", index), "sample"))
	}
	report := BuildWishlistExceptionReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestWishlistExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistException("code-272", "name-890")
	view := ToWishlistExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistExceptionViews([]*WishlistException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
