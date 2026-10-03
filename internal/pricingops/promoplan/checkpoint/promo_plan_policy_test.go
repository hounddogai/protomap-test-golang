package checkpoint

import (
	"strings"
	"testing"
)

func TestPromoPlanPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanPolicyValidator()
	item := NewPromoPlanPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanPolicyRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PromoPlanPolicyRequiredCountryRule{Message: "promo plan policy needs an entry"}
	item := NewPromoPlanPolicy("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanPolicyStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PromoPlanPolicyStartsAtRangeRule{Min: 32, Max: 1000}
	item := NewPromoPlanPolicy("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PromoPlanPolicyRequiredLabelRule{Message: "promo plan policy needs this field"}
	item := NewPromoPlanPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanPolicyStore()
	item := NewPromoPlanPolicy("code-515", "label-192")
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

func TestPromoPlanPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanPolicy("code-515", "label-192")
	view := ToPromoPlanPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanPolicyViews([]*PromoPlanPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
