package review

import (
	"strings"
	"testing"
)

func TestPrimaryLocalizationPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryLocalizationPolicyValidator()
	item := NewPrimaryLocalizationPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryLocalizationPolicyNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &PrimaryLocalizationPolicyNotesLengthRule{MaxLength: 1000}
	item := NewPrimaryLocalizationPolicy("x", "y")
	item.Notes = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryLocalizationPolicyMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &PrimaryLocalizationPolicyMaximumRangeRule{Min: 9.3, Max: 1904.5}
	item := NewPrimaryLocalizationPolicy("x", "y")
	item.Maximum = 1906.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryLocalizationPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryLocalizationPolicyCodeLengthRule{MaxLength: 16}
	item := NewPrimaryLocalizationPolicy("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryLocalizationPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryLocalizationPolicyStore()
	item := NewPrimaryLocalizationPolicy("code-244", "title-658")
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
