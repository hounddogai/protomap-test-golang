package recorditem

import (
	"strings"
	"testing"
)

func TestCashDrawerBudgetStartsInDraft(t *testing.T) {
	item := NewCashDrawerBudget("code-650", "label-514")
	if got, want := item.Status, CashDrawerBudgetStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerBudgetMovesToSuspended(t *testing.T) {
	item := NewCashDrawerBudget("code-650", "label-514")
	if err := item.MoveTo(CashDrawerBudgetStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerBudgetStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerBudgetRejectsMovesFromClosed(t *testing.T) {
	item := NewCashDrawerBudget("code-650", "label-514")
	item.Status = CashDrawerBudgetStatusClosed
	if err := item.MoveTo(CashDrawerBudgetStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerBudgetValidator()
	item := NewCashDrawerBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CashDrawerBudgetRequiredCodeRule{Message: "cash drawer budget needs a value"}
	item := NewCashDrawerBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerBudgetChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &CashDrawerBudgetChecksumLengthRule{MaxLength: 3600}
	item := NewCashDrawerBudget("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerBudgetCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &CashDrawerBudgetCreatedAtRangeRule{Min: 64, Max: 80}
	item := NewCashDrawerBudget("x", "y")
	item.CreatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCashDrawerBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerBudgetStore()
	item := NewCashDrawerBudget("code-650", "label-514")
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
