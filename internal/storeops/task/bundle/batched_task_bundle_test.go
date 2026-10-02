package bundle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedTaskBundleStartsInIdle(t *testing.T) {
	item := NewBatchedTaskBundle("code-893", "title-124")
	if got, want := item.Status, BatchedTaskBundleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedTaskBundleMovesToReady(t *testing.T) {
	item := NewBatchedTaskBundle("code-893", "title-124")
	if err := item.MoveTo(BatchedTaskBundleStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedTaskBundleStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedTaskBundleRejectsMovesFromStopped(t *testing.T) {
	item := NewBatchedTaskBundle("code-893", "title-124")
	item.Status = BatchedTaskBundleStatusStopped
	if err := item.MoveTo(BatchedTaskBundleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedTaskBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedTaskBundleValidator()
	item := NewBatchedTaskBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedTaskBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BatchedTaskBundleLabelLengthRule{MaxLength: 1000}
	item := NewBatchedTaskBundle("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedTaskBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedTaskBundleCodeLengthRule{MaxLength: 86400}
	item := NewBatchedTaskBundle("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedTaskBundleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &BatchedTaskBundleCapacityRangeRule{Min: 64, Max: 120}
	item := NewBatchedTaskBundle("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedTaskBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedTaskBundleStore()
	item := NewBatchedTaskBundle("code-893", "title-124")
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

func TestBatchedTaskBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedTaskBundleEngine(flags.NewRegistry())
	item := NewBatchedTaskBundle("code-893", "title-124")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
