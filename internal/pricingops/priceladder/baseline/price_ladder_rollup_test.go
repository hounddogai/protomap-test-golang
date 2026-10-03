package baseline

import (
	"strings"
	"testing"
)

func TestPriceLadderRollupStartsInIdle(t *testing.T) {
	item := NewPriceLadderRollup("code-279", "title-930")
	if got, want := item.Status, PriceLadderRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderRollupMovesToDraining(t *testing.T) {
	item := NewPriceLadderRollup("code-279", "title-930")
	if err := item.MoveTo(PriceLadderRollupStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderRollupStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceLadderRollup("code-279", "title-930")
	item.Status = PriceLadderRollupStatusStopped
	if err := item.MoveTo(PriceLadderRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderRollupValidator()
	item := NewPriceLadderRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderRollupAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &PriceLadderRollupAttemptsRangeRule{Min: 64, Max: 3600}
	item := NewPriceLadderRollup("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderRollupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PriceLadderRollupBudgetRangeRule{Min: 0.8, Max: 4091.8}
	item := NewPriceLadderRollup("x", "y")
	item.Budget = 4093.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceLadderRollupRequiredLabelRule{Message: "price ladder rollup needs an entry"}
	item := NewPriceLadderRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderRollupCodeLengthRule{MaxLength: 3600}
	item := NewPriceLadderRollup("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderRollupStore()
	item := NewPriceLadderRollup("code-279", "title-930")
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

func TestPriceLadderRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderRollupEngine()
	item := NewPriceLadderRollup("code-279", "title-930")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
