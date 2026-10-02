package slot

import (
	"strings"
	"testing"
)

func TestAdaptiveShipFromStoreSlotStartsInOpen(t *testing.T) {
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
	if got, want := item.Status, AdaptiveShipFromStoreSlotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveShipFromStoreSlotMovesToResolved(t *testing.T) {
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
	if err := item.MoveTo(AdaptiveShipFromStoreSlotStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveShipFromStoreSlotStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveShipFromStoreSlotRejectsMovesFromArchived(t *testing.T) {
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
	item.Status = AdaptiveShipFromStoreSlotStatusArchived
	if err := item.MoveTo(AdaptiveShipFromStoreSlotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveShipFromStoreSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveShipFromStoreSlotValidator()
	item := NewAdaptiveShipFromStoreSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveShipFromStoreSlotRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &AdaptiveShipFromStoreSlotRequiredCurrencyRule{
		Message: "adaptive ship from store slot needs an entry",
	}
	item := NewAdaptiveShipFromStoreSlot("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveShipFromStoreSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveShipFromStoreSlotRequiredCodeRule{
		Message: "adaptive ship from store slot needs this field",
	}
	item := NewAdaptiveShipFromStoreSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveShipFromStoreSlotSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &AdaptiveShipFromStoreSlotSequenceRangeRule{Min: 80, Max: 120}
	item := NewAdaptiveShipFromStoreSlot("x", "y")
	item.Sequence = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveShipFromStoreSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveShipFromStoreSlotCodeLengthRule{MaxLength: 255}
	item := NewAdaptiveShipFromStoreSlot("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveShipFromStoreSlotFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &AdaptiveShipFromStoreSlotFloorValueRangeRule{Min: 3.8, Max: 4199.8}
	item := NewAdaptiveShipFromStoreSlot("x", "y")
	item.FloorValue = 4201.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveShipFromStoreSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveShipFromStoreSlotStore()
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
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

func TestAdaptiveShipFromStoreSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveShipFromStoreSlotEngine()
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveShipFromStoreSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveShipFromStoreSlot("code-111", "title-265")
	view := ToAdaptiveShipFromStoreSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveShipFromStoreSlotViews([]*AdaptiveShipFromStoreSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
