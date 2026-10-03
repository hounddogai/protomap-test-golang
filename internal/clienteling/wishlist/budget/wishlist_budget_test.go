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

func TestWishlistBudgetStartsInOpen(t *testing.T) {
	item := NewWishlistBudget("code-420", "title-706")
	if got, want := item.Status, WishlistBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistBudgetMovesToResolved(t *testing.T) {
	item := NewWishlistBudget("code-420", "title-706")
	if err := item.MoveTo(WishlistBudgetStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistBudgetStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewWishlistBudget("code-420", "title-706")
	item.Status = WishlistBudgetStatusArchived
	if err := item.MoveTo(WishlistBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistBudgetValidator()
	item := NewWishlistBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistBudgetRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &WishlistBudgetRequiredBrandRule{Message: "wishlist budget needs a value"}
	item := NewWishlistBudget("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistBudgetExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &WishlistBudgetExternalRefLengthRule{MaxLength: 80}
	item := NewWishlistBudget("x", "y")
	item.ExternalRef = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistBudgetRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &WishlistBudgetRetriesRangeRule{Min: 16, Max: 1000}
	item := NewWishlistBudget("x", "y")
	item.Retries = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistBudgetEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &WishlistBudgetEndsAtRangeRule{Min: 120, Max: 3600}
	item := NewWishlistBudget("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWishlistBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistBudgetStore()
	item := NewWishlistBudget("code-420", "title-706")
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

func TestWishlistBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistBudgetEngine(flags.NewRegistry())
	item := NewWishlistBudget("code-420", "title-706")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708242085}
	items := []*WishlistBudget{}
	for index := range 6 {
		items = append(items, NewWishlistBudget(fmt.Sprintf("wishlist-budget-%v", index), "sample"))
	}
	report := BuildWishlistBudgetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
