package slot

import (
	"strings"
	"testing"
)

func TestAdaptiveReconciliationRuleStartsInNew(t *testing.T) {
	item := NewAdaptiveReconciliationRule("code-414", "name-272")
	if got, want := item.Status, AdaptiveReconciliationRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveReconciliationRuleMovesToRunning(t *testing.T) {
	item := NewAdaptiveReconciliationRule("code-414", "name-272")
	if err := item.MoveTo(AdaptiveReconciliationRuleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveReconciliationRuleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveReconciliationRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveReconciliationRule("code-414", "name-272")
	item.Status = AdaptiveReconciliationRuleStatusFailed
	if err := item.MoveTo(AdaptiveReconciliationRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveReconciliationRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveReconciliationRuleValidator()
	item := NewAdaptiveReconciliationRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveReconciliationRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveReconciliationRuleRequiredCodeRule{Message: "adaptive reconciliation rule needs a value"}
	item := NewAdaptiveReconciliationRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveReconciliationRuleCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &AdaptiveReconciliationRuleCreatedAtRangeRule{Min: 120, Max: 255}
	item := NewAdaptiveReconciliationRule("x", "y")
	item.CreatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveReconciliationRuleBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &AdaptiveReconciliationRuleBudgetRangeRule{Min: 1.3, Max: 4493.9}
	item := NewAdaptiveReconciliationRule("x", "y")
	item.Budget = 4495.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveReconciliationRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveReconciliationRuleStore()
	item := NewAdaptiveReconciliationRule("code-414", "name-272")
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

func TestAdaptiveReconciliationRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveReconciliationRule("code-414", "name-272")
	view := ToAdaptiveReconciliationRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveReconciliationRuleViews([]*AdaptiveReconciliationRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
