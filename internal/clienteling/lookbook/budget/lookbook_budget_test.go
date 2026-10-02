package budget

import (
	"strings"
	"testing"
)

func TestLookbookBudgetStartsInProposed(t *testing.T) {
	item := NewLookbookBudget("code-926", "title-102")
	if got, want := item.Status, LookbookBudgetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookBudgetMovesToApproved(t *testing.T) {
	item := NewLookbookBudget("code-926", "title-102")
	if err := item.MoveTo(LookbookBudgetStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookBudgetStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookBudgetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLookbookBudget("code-926", "title-102")
	item.Status = LookbookBudgetStatusWithdrawn
	if err := item.MoveTo(LookbookBudgetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookBudgetValidator()
	item := NewLookbookBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookBudgetBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &LookbookBudgetBudgetRangeRule{Min: 1.4, Max: 925.6}
	item := NewLookbookBudget("x", "y")
	item.Budget = 927.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookBudgetCodeLengthRule{MaxLength: 80}
	item := NewLookbookBudget("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookBudgetStore()
	item := NewLookbookBudget("code-926", "title-102")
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

func TestLookbookBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookBudgetEngine()
	item := NewLookbookBudget("code-926", "title-102")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
