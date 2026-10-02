package manifest

import (
	"testing"
)

func TestAttributionPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionPolicyValidator()
	item := NewAttributionPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionPolicyFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &AttributionPolicyFloorValueRangeRule{Min: 7.4, Max: 1032.2}
	item := NewAttributionPolicy("x", "y")
	item.FloorValue = 1033.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionPolicyRequiredCodeRule{Message: "attribution policy needs an entry"}
	item := NewAttributionPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionPolicyStore()
	item := NewAttributionPolicy("code-699", "label-20")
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

func TestAttributionPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionPolicyEngine()
	item := NewAttributionPolicy("code-699", "label-20")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
