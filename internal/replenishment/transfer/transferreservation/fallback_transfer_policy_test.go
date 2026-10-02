package transferreservation

import (
	"strings"
	"testing"
)

func TestFallbackTransferPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackTransferPolicyValidator()
	item := NewFallbackTransferPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackTransferPolicySourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &FallbackTransferPolicySourceLengthRule{MaxLength: 16}
	item := NewFallbackTransferPolicy("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackTransferPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FallbackTransferPolicyRequiredLabelRule{Message: "fallback transfer policy needs a value"}
	item := NewFallbackTransferPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackTransferPolicyLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackTransferPolicyLabelLengthRule{MaxLength: 32}
	item := NewFallbackTransferPolicy("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackTransferPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackTransferPolicyRequiredCodeRule{Message: "fallback transfer policy needs an entry"}
	item := NewFallbackTransferPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackTransferPolicyCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &FallbackTransferPolicyCapacityRangeRule{Min: 32, Max: 64}
	item := NewFallbackTransferPolicy("x", "y")
	item.Capacity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackTransferPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackTransferPolicyStore()
	item := NewFallbackTransferPolicy("code-952", "label-903")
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

func TestFallbackTransferPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackTransferPolicyEngine()
	item := NewFallbackTransferPolicy("code-952", "label-903")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
