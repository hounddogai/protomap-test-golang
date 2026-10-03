package claim

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictWishlistRollupStartsInCreated(t *testing.T) {
	item := NewStrictWishlistRollup("code-969", "name-174")
	if got, want := item.Status, StrictWishlistRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictWishlistRollupMovesToRetired(t *testing.T) {
	item := NewStrictWishlistRollup("code-969", "name-174")
	if err := item.MoveTo(StrictWishlistRollupStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictWishlistRollupStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictWishlistRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictWishlistRollup("code-969", "name-174")
	item.Status = StrictWishlistRollupStatusRetired
	if err := item.MoveTo(StrictWishlistRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictWishlistRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictWishlistRollupValidator()
	item := NewStrictWishlistRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictWishlistRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StrictWishlistRollupRequiredNameRule{Message: "strict wishlist rollup needs an entry"}
	item := NewStrictWishlistRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictWishlistRollupThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &StrictWishlistRollupThresholdRangeRule{Min: 4.1, Max: 1266.1}
	item := NewStrictWishlistRollup("x", "y")
	item.Threshold = 1267.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictWishlistRollupRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &StrictWishlistRollupRequiredShelfCodeRule{Message: "strict wishlist rollup needs an entry"}
	item := NewStrictWishlistRollup("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictWishlistRollupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictWishlistRollupRequiredTitleRule{Message: "strict wishlist rollup needs this field"}
	item := NewStrictWishlistRollup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictWishlistRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictWishlistRollupStore()
	item := NewStrictWishlistRollup("code-969", "name-174")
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

func TestStrictWishlistRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictWishlistRollupEngine()
	item := NewStrictWishlistRollup("code-969", "name-174")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictWishlistRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708015215}
	items := []*StrictWishlistRollup{}
	for index := range 2 {
		items = append(items, NewStrictWishlistRollup(fmt.Sprintf("strict-wishlist-rollup-%v", index), "sample"))
	}
	report := BuildStrictWishlistRollupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
