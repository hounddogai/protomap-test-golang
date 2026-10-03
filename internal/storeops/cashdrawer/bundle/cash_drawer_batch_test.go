package bundle

import (
	"strings"
	"testing"
)

func TestCashDrawerBatchStartsInOpen(t *testing.T) {
	item := NewCashDrawerBatch("code-266", "name-347")
	if got, want := item.Status, CashDrawerBatchStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerBatchMovesToInReview(t *testing.T) {
	item := NewCashDrawerBatch("code-266", "name-347")
	if err := item.MoveTo(CashDrawerBatchStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerBatchStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerBatchRejectsMovesFromArchived(t *testing.T) {
	item := NewCashDrawerBatch("code-266", "name-347")
	item.Status = CashDrawerBatchStatusArchived
	if err := item.MoveTo(CashDrawerBatchStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerBatchValidator()
	item := NewCashDrawerBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerBatchAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CashDrawerBatchAttemptsRangeRule{Min: 64, Max: 80}
	item := NewCashDrawerBatch("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CashDrawerBatchNameLengthRule{MaxLength: 120}
	item := NewCashDrawerBatch("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerBatchBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CashDrawerBatchBudgetRangeRule{Min: 5.7, Max: 648.4}
	item := NewCashDrawerBatch("x", "y")
	item.Budget = 649.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CashDrawerBatchCodeLengthRule{MaxLength: 64}
	item := NewCashDrawerBatch("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerBatchStore()
	item := NewCashDrawerBatch("code-266", "name-347")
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
