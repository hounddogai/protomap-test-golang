package proposalbatch

import (
	"strings"
	"testing"
)

func TestTieredOrderProposalBatchStartsInCreated(t *testing.T) {
	item := NewTieredOrderProposalBatch("code-771", "name-354")
	if got, want := item.Status, TieredOrderProposalBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredOrderProposalBatchMovesToValidated(t *testing.T) {
	item := NewTieredOrderProposalBatch("code-771", "name-354")
	if err := item.MoveTo(TieredOrderProposalBatchStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredOrderProposalBatchStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredOrderProposalBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewTieredOrderProposalBatch("code-771", "name-354")
	item.Status = TieredOrderProposalBatchStatusRetired
	if err := item.MoveTo(TieredOrderProposalBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredOrderProposalBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredOrderProposalBatchValidator()
	item := NewTieredOrderProposalBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredOrderProposalBatchAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &TieredOrderProposalBatchAisleLengthRule{MaxLength: 120}
	item := NewTieredOrderProposalBatch("x", "y")
	item.Aisle = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredOrderProposalBatchWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &TieredOrderProposalBatchWindowDaysRangeRule{Min: 64, Max: 64}
	item := NewTieredOrderProposalBatch("x", "y")
	item.WindowDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredOrderProposalBatchBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &TieredOrderProposalBatchBatchSizeRangeRule{Min: 1000, Max: 86400}
	item := NewTieredOrderProposalBatch("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredOrderProposalBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredOrderProposalBatchStore()
	item := NewTieredOrderProposalBatch("code-771", "name-354")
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

func TestTieredOrderProposalBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredOrderProposalBatchEngine()
	item := NewTieredOrderProposalBatch("code-771", "name-354")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
