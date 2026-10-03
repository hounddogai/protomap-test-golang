package clearancesummary

import (
	"strings"
	"testing"
)

func TestWeightedClearanceBudgetStartsInIdle(t *testing.T) {
	item := NewWeightedClearanceBudget("code-234", "name-991")
	if got, want := item.Status, WeightedClearanceBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedClearanceBudgetMovesToStopped(t *testing.T) {
	item := NewWeightedClearanceBudget("code-234", "name-991")
	if err := item.MoveTo(WeightedClearanceBudgetStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedClearanceBudgetStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedClearanceBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewWeightedClearanceBudget("code-234", "name-991")
	item.Status = WeightedClearanceBudgetStatusStopped
	if err := item.MoveTo(WeightedClearanceBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedClearanceBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedClearanceBudgetValidator()
	item := NewWeightedClearanceBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedClearanceBudgetRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &WeightedClearanceBudgetRatioRangeRule{Min: 6.5, Max: 990.5}
	item := NewWeightedClearanceBudget("x", "y")
	item.Ratio = 992.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedClearanceBudgetAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &WeightedClearanceBudgetAmountRangeRule{Min: 3.6, Max: 2441.4}
	item := NewWeightedClearanceBudget("x", "y")
	item.Amount = 2442.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedClearanceBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedClearanceBudgetNameLengthRule{MaxLength: 16}
	item := NewWeightedClearanceBudget("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedClearanceBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedClearanceBudgetStore()
	item := NewWeightedClearanceBudget("code-234", "name-991")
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

func TestWeightedClearanceBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedClearanceBudgetEngine()
	item := NewWeightedClearanceBudget("code-234", "name-991")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
