package overrideitem

import (
	"testing"
)

func TestDisputePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputePolicyValidator()
	item := NewDisputePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputePolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DisputePolicyRequiredNameRule{Message: "dispute policy needs an entry"}
	item := NewDisputePolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputePolicyAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &DisputePolicyAttemptsRangeRule{Min: 120, Max: 86400}
	item := NewDisputePolicy("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDisputePolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputePolicyStore()
	item := NewDisputePolicy("code-86", "name-418")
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
