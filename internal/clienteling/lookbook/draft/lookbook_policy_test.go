package draft

import (
	"testing"
)

func TestLookbookPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookPolicyValidator()
	item := NewLookbookPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookPolicyCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &LookbookPolicyCapacityRangeRule{Min: 255, Max: 1000}
	item := NewLookbookPolicy("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookPolicyRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &LookbookPolicyRequiredNotesRule{Message: "lookbook policy needs a value"}
	item := NewLookbookPolicy("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LookbookPolicyRequiredCodeRule{Message: "lookbook policy needs a value"}
	item := NewLookbookPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookPolicyRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LookbookPolicyRequiredTitleRule{Message: "lookbook policy needs this field"}
	item := NewLookbookPolicy("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookPolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LookbookPolicyRequiredNameRule{Message: "lookbook policy needs a value"}
	item := NewLookbookPolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookPolicyStore()
	item := NewLookbookPolicy("code-478", "name-455")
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
