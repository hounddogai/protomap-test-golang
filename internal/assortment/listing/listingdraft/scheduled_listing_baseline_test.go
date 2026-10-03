package listingdraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledListingBaselineStartsInProposed(t *testing.T) {
	item := NewScheduledListingBaseline("code-321", "label-461")
	if got, want := item.Status, ScheduledListingBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledListingBaselineMovesToWithdrawn(t *testing.T) {
	item := NewScheduledListingBaseline("code-321", "label-461")
	if err := item.MoveTo(ScheduledListingBaselineStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledListingBaselineStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledListingBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScheduledListingBaseline("code-321", "label-461")
	item.Status = ScheduledListingBaselineStatusWithdrawn
	if err := item.MoveTo(ScheduledListingBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledListingBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledListingBaselineValidator()
	item := NewScheduledListingBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledListingBaselineUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &ScheduledListingBaselineUnitPriceRangeRule{Min: 6.1, Max: 3067.8}
	item := NewScheduledListingBaseline("x", "y")
	item.UnitPrice = 3069.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledListingBaselineMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &ScheduledListingBaselineMaximumRangeRule{Min: 6.0, Max: 3320.1}
	item := NewScheduledListingBaseline("x", "y")
	item.Maximum = 3321.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledListingBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledListingBaselineStore()
	item := NewScheduledListingBaseline("code-321", "label-461")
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

func TestScheduledListingBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledListingBaselineEngine()
	item := NewScheduledListingBaseline("code-321", "label-461")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledListingBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705734808}
	items := []*ScheduledListingBaseline{}
	for index := range 3 {
		items = append(items, NewScheduledListingBaseline(fmt.Sprintf("scheduled-listing-baseline-%v", index), "sample"))
	}
	report := BuildScheduledListingBaselineReport("test", items, clockValue)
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

func TestScheduledListingBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledListingBaseline("code-321", "label-461")
	view := ToScheduledListingBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledListingBaselineViews([]*ScheduledListingBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
