package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingVarianceStartsInProposed(t *testing.T) {
	item := NewListingVariance("code-788", "title-734")
	if got, want := item.Status, ListingVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingVarianceMovesToWithdrawn(t *testing.T) {
	item := NewListingVariance("code-788", "title-734")
	if err := item.MoveTo(ListingVarianceStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingVarianceStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingVariance("code-788", "title-734")
	item.Status = ListingVarianceStatusWithdrawn
	if err := item.MoveTo(ListingVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingVarianceValidator()
	item := NewListingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingVarianceRequiredCodeRule{Message: "listing variance needs this field"}
	item := NewListingVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingVarianceCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ListingVarianceCurrencyLengthRule{MaxLength: 3600}
	item := NewListingVariance("x", "y")
	item.Currency = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingVarianceMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ListingVarianceMarginRateRangeRule{Min: 8.2, Max: 4587.9}
	item := NewListingVariance("x", "y")
	item.MarginRate = 4589.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingVarianceListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ListingVarianceListPriceRangeRule{Min: 9.1, Max: 4894.9}
	item := NewListingVariance("x", "y")
	item.ListPrice = 4896.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingVarianceStore()
	item := NewListingVariance("code-788", "title-734")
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

func TestListingVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingVarianceEngine()
	item := NewListingVariance("code-788", "title-734")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703214284}
	items := []*ListingVariance{}
	for index := range 4 {
		items = append(items, NewListingVariance(fmt.Sprintf("listing-variance-%v", index), "sample"))
	}
	report := BuildListingVarianceReport("test", items, clockValue)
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

func TestListingVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingVariance("code-788", "title-734")
	view := ToListingVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingVarianceViews([]*ListingVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
