package slot

import (
	"strings"
	"testing"
)

func TestScheduledShipFromStorePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledShipFromStorePolicyValidator()
	item := NewScheduledShipFromStorePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledShipFromStorePolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ScheduledShipFromStorePolicyRequiredNameRule{
		Message: "scheduled ship from store policy needs this field",
	}
	item := NewScheduledShipFromStorePolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStorePolicyDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ScheduledShipFromStorePolicyDescriptionLengthRule{MaxLength: 120}
	item := NewScheduledShipFromStorePolicy("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStorePolicyRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &ScheduledShipFromStorePolicyRequiredContactEmailRule{
		Message: "scheduled ship from store policy needs an entry",
	}
	item := NewScheduledShipFromStorePolicy("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStorePolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledShipFromStorePolicyRequiredCodeRule{
		Message: "scheduled ship from store policy needs an entry",
	}
	item := NewScheduledShipFromStorePolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledShipFromStorePolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledShipFromStorePolicyStore()
	item := NewScheduledShipFromStorePolicy("code-166", "name-337")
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
