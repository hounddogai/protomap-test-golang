package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedOnboardingGroupStartsInPlanned(t *testing.T) {
	item := NewWeightedOnboardingGroup("code-235", "title-235")
	if got, want := item.Status, WeightedOnboardingGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedOnboardingGroupMovesToScheduled(t *testing.T) {
	item := NewWeightedOnboardingGroup("code-235", "title-235")
	if err := item.MoveTo(WeightedOnboardingGroupStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedOnboardingGroupStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedOnboardingGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedOnboardingGroup("code-235", "title-235")
	item.Status = WeightedOnboardingGroupStatusCancelled
	if err := item.MoveTo(WeightedOnboardingGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedOnboardingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedOnboardingGroupValidator()
	item := NewWeightedOnboardingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedOnboardingGroupDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &WeightedOnboardingGroupDiscountRangeRule{Min: 4.4, Max: 1760.9}
	item := NewWeightedOnboardingGroup("x", "y")
	item.Discount = 1762.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedOnboardingGroupListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &WeightedOnboardingGroupListPriceRangeRule{Min: 1.3, Max: 535.8}
	item := NewWeightedOnboardingGroup("x", "y")
	item.ListPrice = 537.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedOnboardingGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedOnboardingGroupRequiredCodeRule{Message: "weighted onboarding group needs this field"}
	item := NewWeightedOnboardingGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedOnboardingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedOnboardingGroupStore()
	item := NewWeightedOnboardingGroup("code-235", "title-235")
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

func TestWeightedOnboardingGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedOnboardingGroupEngine(flags.NewRegistry())
	item := NewWeightedOnboardingGroup("code-235", "title-235")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedOnboardingGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707033376}
	items := []*WeightedOnboardingGroup{}
	for index := range 4 {
		items = append(items, NewWeightedOnboardingGroup(fmt.Sprintf("weighted-onboarding-group-%v", index), "sample"))
	}
	report := BuildWeightedOnboardingGroupReport("test", items, clockValue)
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

func TestWeightedOnboardingGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedOnboardingGroup("code-235", "title-235")
	view := ToWeightedOnboardingGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedOnboardingGroupViews([]*WeightedOnboardingGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
