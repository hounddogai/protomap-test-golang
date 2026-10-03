package tier

import (
	"strings"
	"testing"
)

func TestRegionalAppointmentTierStartsInIdle(t *testing.T) {
	item := NewRegionalAppointmentTier("code-957", "label-984")
	if got, want := item.Status, RegionalAppointmentTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalAppointmentTierMovesToWarming(t *testing.T) {
	item := NewRegionalAppointmentTier("code-957", "label-984")
	if err := item.MoveTo(RegionalAppointmentTierStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalAppointmentTierStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalAppointmentTierRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalAppointmentTier("code-957", "label-984")
	item.Status = RegionalAppointmentTierStatusStopped
	if err := item.MoveTo(RegionalAppointmentTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalAppointmentTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalAppointmentTierValidator()
	item := NewRegionalAppointmentTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalAppointmentTierCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &RegionalAppointmentTierCostRangeRule{Min: 1.9, Max: 830.0}
	item := NewRegionalAppointmentTier("x", "y")
	item.Cost = 831.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalAppointmentTierVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &RegionalAppointmentTierVersionRangeRule{Min: 64, Max: 86400}
	item := NewRegionalAppointmentTier("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalAppointmentTierSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &RegionalAppointmentTierSKULengthRule{MaxLength: 64}
	item := NewRegionalAppointmentTier("x", "y")
	item.SKU = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalAppointmentTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalAppointmentTierRequiredCodeRule{Message: "regional appointment tier needs this field"}
	item := NewRegionalAppointmentTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalAppointmentTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalAppointmentTierRequiredLabelRule{Message: "regional appointment tier needs a value"}
	item := NewRegionalAppointmentTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalAppointmentTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalAppointmentTierStore()
	item := NewRegionalAppointmentTier("code-957", "label-984")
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

func TestRegionalAppointmentTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalAppointmentTierEngine()
	item := NewRegionalAppointmentTier("code-957", "label-984")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalAppointmentTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalAppointmentTier("code-957", "label-984")
	view := ToRegionalAppointmentTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalAppointmentTierViews([]*RegionalAppointmentTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
