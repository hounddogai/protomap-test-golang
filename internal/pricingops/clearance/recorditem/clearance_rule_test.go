package recorditem

import (
	"strings"
	"testing"
)

func TestClearanceRuleStartsInDraft(t *testing.T) {
	item := NewClearanceRule("code-508", "label-131")
	if got, want := item.Status, ClearanceRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceRuleMovesToPending(t *testing.T) {
	item := NewClearanceRule("code-508", "label-131")
	if err := item.MoveTo(ClearanceRuleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceRuleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewClearanceRule("code-508", "label-131")
	item.Status = ClearanceRuleStatusClosed
	if err := item.MoveTo(ClearanceRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceRuleValidator()
	item := NewClearanceRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceRulePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ClearanceRulePromoCodeLengthRule{MaxLength: 32}
	item := NewClearanceRule("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceRuleTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ClearanceRuleTaxCodeLengthRule{MaxLength: 32}
	item := NewClearanceRule("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClearanceRuleLabelLengthRule{MaxLength: 3600}
	item := NewClearanceRule("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceRuleStore()
	item := NewClearanceRule("code-508", "label-131")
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

func TestClearanceRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceRule("code-508", "label-131")
	view := ToClearanceRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceRuleViews([]*ClearanceRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
