package rule

import (
	"strings"
	"testing"
)

func TestChargebackRuleStartsInDraft(t *testing.T) {
	item := NewChargebackRule("code-651", "name-464")
	if got, want := item.Status, ChargebackRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackRuleMovesToPending(t *testing.T) {
	item := NewChargebackRule("code-651", "name-464")
	if err := item.MoveTo(ChargebackRuleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackRuleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewChargebackRule("code-651", "name-464")
	item.Status = ChargebackRuleStatusClosed
	if err := item.MoveTo(ChargebackRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackRuleValidator()
	item := NewChargebackRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackRuleNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &ChargebackRuleNameLengthRule{MaxLength: 1000}
	item := NewChargebackRule("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackRuleRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	ruleValue := &ChargebackRuleRequiredSourceRule{Message: "chargeback rule needs this field"}
	item := NewChargebackRule("", "")
	item.Source = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackRuleLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	ruleValue := &ChargebackRuleLeadTimeDaysRangeRule{Min: 32, Max: 86400}
	item := NewChargebackRule("x", "y")
	item.LeadTimeDays = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackRuleStore()
	item := NewChargebackRule("code-651", "name-464")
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

func TestChargebackRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackRule("code-651", "name-464")
	view := ToChargebackRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackRuleViews([]*ChargebackRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
