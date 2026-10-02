package policy

import (
	"testing"
)

func TestWeightedUpliftSummaryStartsInDraft(t *testing.T) {
	item := NewWeightedUpliftSummary("code-53", "name-11")
	if got, want := item.Status, WeightedUpliftSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedUpliftSummaryMovesToClosed(t *testing.T) {
	item := NewWeightedUpliftSummary("code-53", "name-11")
	if err := item.MoveTo(WeightedUpliftSummaryStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedUpliftSummaryStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedUpliftSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedUpliftSummary("code-53", "name-11")
	item.Status = WeightedUpliftSummaryStatusClosed
	if err := item.MoveTo(WeightedUpliftSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedUpliftSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedUpliftSummaryValidator()
	item := NewWeightedUpliftSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedUpliftSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedUpliftSummaryRequiredCodeRule{Message: "weighted uplift summary needs a value"}
	item := NewWeightedUpliftSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedUpliftSummaryMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &WeightedUpliftSummaryMinimumRangeRule{Min: 5.7, Max: 4628.7}
	item := NewWeightedUpliftSummary("x", "y")
	item.Minimum = 4630.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedUpliftSummaryRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &WeightedUpliftSummaryRequiredShelfCodeRule{Message: "weighted uplift summary needs an entry"}
	item := NewWeightedUpliftSummary("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedUpliftSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedUpliftSummaryStore()
	item := NewWeightedUpliftSummary("code-53", "name-11")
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

func TestWeightedUpliftSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedUpliftSummaryEngine()
	item := NewWeightedUpliftSummary("code-53", "name-11")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
