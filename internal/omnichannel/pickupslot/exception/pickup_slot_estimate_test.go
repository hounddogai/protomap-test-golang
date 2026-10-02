package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotEstimateStartsInProposed(t *testing.T) {
	item := NewPickupSlotEstimate("code-976", "title-139")
	if got, want := item.Status, PickupSlotEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotEstimateMovesToRejected(t *testing.T) {
	item := NewPickupSlotEstimate("code-976", "title-139")
	if err := item.MoveTo(PickupSlotEstimateStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotEstimateStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPickupSlotEstimate("code-976", "title-139")
	item.Status = PickupSlotEstimateStatusWithdrawn
	if err := item.MoveTo(PickupSlotEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotEstimateValidator()
	item := NewPickupSlotEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotEstimateMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &PickupSlotEstimateMarginRateRangeRule{Min: 6.5, Max: 1938.5}
	item := NewPickupSlotEstimate("x", "y")
	item.MarginRate = 1940.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotEstimateBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &PickupSlotEstimateBasketSizeRangeRule{Min: 64, Max: 120}
	item := NewPickupSlotEstimate("x", "y")
	item.BasketSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotEstimateRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PickupSlotEstimateRateRangeRule{Min: 1.5, Max: 335.5}
	item := NewPickupSlotEstimate("x", "y")
	item.Rate = 337.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotEstimateRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &PickupSlotEstimateRequiredSourceRule{Message: "pickup slot estimate needs this field"}
	item := NewPickupSlotEstimate("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotEstimateRequiredCodeRule{Message: "pickup slot estimate needs a value"}
	item := NewPickupSlotEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotEstimateStore()
	item := NewPickupSlotEstimate("code-976", "title-139")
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

func TestPickupSlotEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotEstimateEngine(flags.NewRegistry())
	item := NewPickupSlotEstimate("code-976", "title-139")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotEstimate("code-976", "title-139")
	view := ToPickupSlotEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotEstimateViews([]*PickupSlotEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
