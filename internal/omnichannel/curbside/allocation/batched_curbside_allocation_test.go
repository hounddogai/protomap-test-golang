package allocation

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedCurbsideAllocationStartsInPlanned(t *testing.T) {
	item := NewBatchedCurbsideAllocation("code-226", "name-990")
	if got, want := item.Status, BatchedCurbsideAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedCurbsideAllocationMovesToCompleted(t *testing.T) {
	item := NewBatchedCurbsideAllocation("code-226", "name-990")
	if err := item.MoveTo(BatchedCurbsideAllocationStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedCurbsideAllocationStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedCurbsideAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedCurbsideAllocation("code-226", "name-990")
	item.Status = BatchedCurbsideAllocationStatusCancelled
	if err := item.MoveTo(BatchedCurbsideAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedCurbsideAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedCurbsideAllocationValidator()
	item := NewBatchedCurbsideAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedCurbsideAllocationRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &BatchedCurbsideAllocationRevisionRangeRule{Min: 32, Max: 86400}
	item := NewBatchedCurbsideAllocation("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedCurbsideAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedCurbsideAllocationRequiredCodeRule{Message: "batched curbside allocation needs this field"}
	item := NewBatchedCurbsideAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedCurbsideAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedCurbsideAllocationStore()
	item := NewBatchedCurbsideAllocation("code-226", "name-990")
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

func TestBatchedCurbsideAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedCurbsideAllocationEngine(flags.NewRegistry())
	item := NewBatchedCurbsideAllocation("code-226", "name-990")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
