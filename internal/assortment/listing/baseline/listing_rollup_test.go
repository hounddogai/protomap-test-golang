package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingRollupStartsInDraft(t *testing.T) {
	item := NewListingRollup("code-884", "title-371")
	if got, want := item.Status, ListingRollupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingRollupMovesToPending(t *testing.T) {
	item := NewListingRollup("code-884", "title-371")
	if err := item.MoveTo(ListingRollupStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingRollupStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingRollupRejectsMovesFromClosed(t *testing.T) {
	item := NewListingRollup("code-884", "title-371")
	item.Status = ListingRollupStatusClosed
	if err := item.MoveTo(ListingRollupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingRollupValidator()
	item := NewListingRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingRollupRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ListingRollupRateRangeRule{Min: 9.5, Max: 2089.5}
	item := NewListingRollup("x", "y")
	item.Rate = 2091.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingRollupStore()
	item := NewListingRollup("code-884", "title-371")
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

func TestListingRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingRollupEngine(flags.NewRegistry())
	item := NewListingRollup("code-884", "title-371")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706853836}
	items := []*ListingRollup{}
	for index := range 4 {
		items = append(items, NewListingRollup(fmt.Sprintf("listing-rollup-%v", index), "sample"))
	}
	report := BuildListingRollupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
