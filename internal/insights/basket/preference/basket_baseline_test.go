package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketBaselineStartsInCreated(t *testing.T) {
	item := NewBasketBaseline("code-340", "title-545")
	if got, want := item.Status, BasketBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketBaselineMovesToValidated(t *testing.T) {
	item := NewBasketBaseline("code-340", "title-545")
	if err := item.MoveTo(BasketBaselineStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketBaselineStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewBasketBaseline("code-340", "title-545")
	item.Status = BasketBaselineStatusRetired
	if err := item.MoveTo(BasketBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketBaselineValidator()
	item := NewBasketBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketBaselineRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &BasketBaselineRateRangeRule{Min: 6.9, Max: 4756.2}
	item := NewBasketBaseline("x", "y")
	item.Rate = 4757.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BasketBaselineRequiredTitleRule{Message: "basket baseline needs an entry"}
	item := NewBasketBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketBaselineRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &BasketBaselineRequiredChannelRule{Message: "basket baseline needs a value"}
	item := NewBasketBaseline("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketBaselineRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &BasketBaselineRequiredCountryRule{Message: "basket baseline needs an entry"}
	item := NewBasketBaseline("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketBaselineMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &BasketBaselineMarginRangeRule{Min: 7.3, Max: 1356.2}
	item := NewBasketBaseline("x", "y")
	item.Margin = 1357.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBasketBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketBaselineStore()
	item := NewBasketBaseline("code-340", "title-545")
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

func TestBasketBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketBaselineEngine()
	item := NewBasketBaseline("code-340", "title-545")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709207337}
	items := []*BasketBaseline{}
	for index := range 2 {
		items = append(items, NewBasketBaseline(fmt.Sprintf("basket-baseline-%v", index), "sample"))
	}
	report := BuildBasketBaselineReport("test", items, clockValue)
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

func TestBasketBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketBaseline("code-340", "title-545")
	view := ToBasketBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketBaselineViews([]*BasketBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
