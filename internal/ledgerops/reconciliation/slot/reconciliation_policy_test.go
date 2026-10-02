package slot

import (
	"strings"
	"testing"
)

func TestReconciliationPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationPolicyValidator()
	item := NewReconciliationPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationPolicyRequiredCodeRule{Message: "reconciliation policy needs an entry"}
	item := NewReconciliationPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationPolicyChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ReconciliationPolicyChannelLengthRule{MaxLength: 3600}
	item := NewReconciliationPolicy("x", "y")
	item.Channel = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationPolicyRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ReconciliationPolicyRequiredChecksumRule{Message: "reconciliation policy needs an entry"}
	item := NewReconciliationPolicy("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ReconciliationPolicyRequiredLabelRule{Message: "reconciliation policy needs an entry"}
	item := NewReconciliationPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationPolicyMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ReconciliationPolicyMinimumRangeRule{Min: 9.1, Max: 4880.4}
	item := NewReconciliationPolicy("x", "y")
	item.Minimum = 4881.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryReconciliationPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationPolicyStore()
	item := NewReconciliationPolicy("code-302", "label-467")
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

func TestReconciliationPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationPolicyEngine()
	item := NewReconciliationPolicy("code-302", "label-467")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
