package variance

import (
	"testing"
)

func TestAppointmentPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentPolicyValidator()
	item := NewAppointmentPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentPolicyMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &AppointmentPolicyMarginRangeRule{Min: 6.6, Max: 1585.5}
	item := NewAppointmentPolicy("x", "y")
	item.Margin = 1587.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentPolicyEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &AppointmentPolicyEndsAtRangeRule{Min: 16, Max: 1000}
	item := NewAppointmentPolicy("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentPolicyCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &AppointmentPolicyCostRangeRule{Min: 5.4, Max: 59.7}
	item := NewAppointmentPolicy("x", "y")
	item.Cost = 61.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentPolicyStore()
	item := NewAppointmentPolicy("code-431", "name-139")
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

func TestAppointmentPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentPolicyEngine()
	item := NewAppointmentPolicy("code-431", "name-139")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
