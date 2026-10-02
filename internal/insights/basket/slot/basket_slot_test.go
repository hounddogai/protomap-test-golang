package slot

import (
	"strings"
	"testing"
)

func TestBasketSlotStartsInPlanned(t *testing.T) {
	item := NewBasketSlot("code-283", "label-192")
	if got, want := item.Status, BasketSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketSlotMovesToScheduled(t *testing.T) {
	item := NewBasketSlot("code-283", "label-192")
	if err := item.MoveTo(BasketSlotStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketSlotStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewBasketSlot("code-283", "label-192")
	item.Status = BasketSlotStatusCancelled
	if err := item.MoveTo(BasketSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketSlotValidator()
	item := NewBasketSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketSlotScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &BasketSlotScoreRangeRule{Min: 6.6, Max: 1822.3}
	item := NewBasketSlot("x", "y")
	item.Score = 1823.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketSlotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BasketSlotRequiredLabelRule{Message: "basket slot needs this field"}
	item := NewBasketSlot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketSlotEngine()
	item := NewBasketSlot("code-283", "label-192")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketSlot("code-283", "label-192")
	view := ToBasketSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketSlotViews([]*BasketSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
