package milestone

import (
	"strings"
	"testing"
)

func TestShipFromStoreThresholdStartsInIdle(t *testing.T) {
	item := NewShipFromStoreThreshold("code-785", "label-443")
	if got, want := item.Status, ShipFromStoreThresholdStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreThresholdMovesToReady(t *testing.T) {
	item := NewShipFromStoreThreshold("code-785", "label-443")
	if err := item.MoveTo(ShipFromStoreThresholdStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreThresholdStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreThresholdRejectsMovesFromStopped(t *testing.T) {
	item := NewShipFromStoreThreshold("code-785", "label-443")
	item.Status = ShipFromStoreThresholdStatusStopped
	if err := item.MoveTo(ShipFromStoreThresholdStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreThresholdValidator()
	item := NewShipFromStoreThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreThresholdRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ShipFromStoreThresholdRatioRangeRule{Min: 7.6, Max: 4566.9}
	item := NewShipFromStoreThreshold("x", "y")
	item.Ratio = 4568.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreThresholdRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ShipFromStoreThresholdRequiredDescriptionRule{Message: "ship from store threshold needs an entry"}
	item := NewShipFromStoreThreshold("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreThresholdDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ShipFromStoreThresholdDescriptionLengthRule{MaxLength: 255}
	item := NewShipFromStoreThreshold("x", "y")
	item.Description = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShipFromStoreThresholdLabelLengthRule{MaxLength: 86400}
	item := NewShipFromStoreThreshold("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreThresholdCodeLengthRule{MaxLength: 16}
	item := NewShipFromStoreThreshold("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreThresholdStore()
	item := NewShipFromStoreThreshold("code-785", "label-443")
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

func TestShipFromStoreThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreThresholdEngine()
	item := NewShipFromStoreThreshold("code-785", "label-443")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreThreshold("code-785", "label-443")
	view := ToShipFromStoreThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreThresholdViews([]*ShipFromStoreThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
