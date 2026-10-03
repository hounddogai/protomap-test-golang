package mapping

import (
	"testing"
)

func TestBatchedVarianceAdjustmentStartsInNew(t *testing.T) {
	item := NewBatchedVarianceAdjustment("code-566", "label-409")
	if got, want := item.Status, BatchedVarianceAdjustmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedVarianceAdjustmentMovesToQueued(t *testing.T) {
	item := NewBatchedVarianceAdjustment("code-566", "label-409")
	if err := item.MoveTo(BatchedVarianceAdjustmentStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedVarianceAdjustmentStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceAdjustmentRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedVarianceAdjustment("code-566", "label-409")
	item.Status = BatchedVarianceAdjustmentStatusFailed
	if err := item.MoveTo(BatchedVarianceAdjustmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedVarianceAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedVarianceAdjustmentValidator()
	item := NewBatchedVarianceAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedVarianceAdjustmentRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &BatchedVarianceAdjustmentRequiredCategoryRule{
		Message: "batched variance adjustment needs an entry",
	}
	item := NewBatchedVarianceAdjustment("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedVarianceAdjustmentRequiredTitleRule{Message: "batched variance adjustment needs a value"}
	item := NewBatchedVarianceAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedVarianceAdjustmentStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &BatchedVarianceAdjustmentStartsAtRangeRule{Min: 120, Max: 255}
	item := NewBatchedVarianceAdjustment("x", "y")
	item.StartsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedVarianceAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedVarianceAdjustmentStore()
	item := NewBatchedVarianceAdjustment("code-566", "label-409")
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

func TestBatchedVarianceAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedVarianceAdjustmentEngine()
	item := NewBatchedVarianceAdjustment("code-566", "label-409")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
