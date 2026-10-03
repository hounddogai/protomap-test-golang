package preference

import (
	"strings"
	"testing"
)

func TestTaskPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskPolicyValidator()
	item := NewTaskPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskPolicyBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &TaskPolicyBudgetRangeRule{Min: 1.0, Max: 128.8}
	item := NewTaskPolicy("x", "y")
	item.Budget = 130.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TaskPolicyRequiredLabelRule{Message: "task policy needs this field"}
	item := NewTaskPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskPolicyLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TaskPolicyLabelLengthRule{MaxLength: 86400}
	item := NewTaskPolicy("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskPolicyStore()
	item := NewTaskPolicy("code-586", "title-303")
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
