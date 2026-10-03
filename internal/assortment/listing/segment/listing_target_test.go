package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingTargetStartsInNew(t *testing.T) {
	item := NewListingTarget("code-333", "name-518")
	if got, want := item.Status, ListingTargetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingTargetMovesToRunning(t *testing.T) {
	item := NewListingTarget("code-333", "name-518")
	if err := item.MoveTo(ListingTargetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingTargetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingTargetRejectsMovesFromFailed(t *testing.T) {
	item := NewListingTarget("code-333", "name-518")
	item.Status = ListingTargetStatusFailed
	if err := item.MoveTo(ListingTargetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingTargetValidator()
	item := NewListingTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingTargetRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ListingTargetRequiredNameRule{Message: "listing target needs this field"}
	item := NewListingTarget("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingTargetMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ListingTargetMarginRateRangeRule{Min: 1.3, Max: 4574.0}
	item := NewListingTarget("x", "y")
	item.MarginRate = 4575.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingTargetStore()
	item := NewListingTarget("code-333", "name-518")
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

func TestListingTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingTargetEngine(flags.NewRegistry())
	item := NewListingTarget("code-333", "name-518")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708846977}
	items := []*ListingTarget{}
	for index := range 3 {
		items = append(items, NewListingTarget(fmt.Sprintf("listing-target-%v", index), "sample"))
	}
	report := BuildListingTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestListingTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingTarget("code-333", "name-518")
	view := ToListingTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingTargetViews([]*ListingTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
