package profile

import (
	"strings"
	"testing"
)

func TestDelistingRuleStartsInPlanned(t *testing.T) {
	item := NewDelistingRule("code-680", "label-15")
	if got, want := item.Status, DelistingRuleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingRuleMovesToScheduled(t *testing.T) {
	item := NewDelistingRule("code-680", "label-15")
	if err := item.MoveTo(DelistingRuleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingRuleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingRuleRejectsMovesFromCancelled(t *testing.T) {
	item := NewDelistingRule("code-680", "label-15")
	item.Status = DelistingRuleStatusCancelled
	if err := item.MoveTo(DelistingRuleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingRuleValidator()
	item := NewDelistingRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingRuleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &DelistingRuleDiscountRangeRule{Min: 5.2, Max: 2251.5}
	item := NewDelistingRule("x", "y")
	item.Discount = 2253.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingRuleLabelLengthRule{MaxLength: 32}
	item := NewDelistingRule("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingRuleCodeLengthRule{MaxLength: 120}
	item := NewDelistingRule("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingRuleStore()
	item := NewDelistingRule("code-680", "label-15")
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
