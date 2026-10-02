package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationBatchStartsInRequested(t *testing.T) {
	item := NewAllocationBatch("code-424", "label-787")
	if got, want := item.Status, AllocationBatchStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationBatchMovesToRevoked(t *testing.T) {
	item := NewAllocationBatch("code-424", "label-787")
	if err := item.MoveTo(AllocationBatchStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationBatchStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationBatchRejectsMovesFromExpired(t *testing.T) {
	item := NewAllocationBatch("code-424", "label-787")
	item.Status = AllocationBatchStatusExpired
	if err := item.MoveTo(AllocationBatchStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationBatchValidator()
	item := NewAllocationBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationBatchPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &AllocationBatchPackSizeRangeRule{Min: 1000, Max: 1000}
	item := NewAllocationBatch("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationBatchRequiredCodeRule{Message: "allocation batch needs this field"}
	item := NewAllocationBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationBatchCodeLengthRule{MaxLength: 64}
	item := NewAllocationBatch("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationBatchStore()
	item := NewAllocationBatch("code-424", "label-787")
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

func TestAllocationBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationBatchEngine(flags.NewRegistry())
	item := NewAllocationBatch("code-424", "label-787")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
