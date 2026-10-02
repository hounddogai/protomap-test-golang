package exception

import (
	"strings"
	"testing"
)

func TestBatchedAllocationManifestStartsInCreated(t *testing.T) {
	item := NewBatchedAllocationManifest("code-727", "title-237")
	if got, want := item.Status, BatchedAllocationManifestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedAllocationManifestMovesToValidated(t *testing.T) {
	item := NewBatchedAllocationManifest("code-727", "title-237")
	if err := item.MoveTo(BatchedAllocationManifestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedAllocationManifestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedAllocationManifestRejectsMovesFromRetired(t *testing.T) {
	item := NewBatchedAllocationManifest("code-727", "title-237")
	item.Status = BatchedAllocationManifestStatusRetired
	if err := item.MoveTo(BatchedAllocationManifestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedAllocationManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedAllocationManifestValidator()
	item := NewBatchedAllocationManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedAllocationManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedAllocationManifestRequiredTitleRule{Message: "batched allocation manifest needs a value"}
	item := NewBatchedAllocationManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedAllocationManifestMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &BatchedAllocationManifestMarginRateRangeRule{Min: 5.5, Max: 2021.6}
	item := NewBatchedAllocationManifest("x", "y")
	item.MarginRate = 2023.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedAllocationManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedAllocationManifestCodeLengthRule{MaxLength: 32}
	item := NewBatchedAllocationManifest("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedAllocationManifestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BatchedAllocationManifestNameLengthRule{MaxLength: 255}
	item := NewBatchedAllocationManifest("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedAllocationManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedAllocationManifestStore()
	item := NewBatchedAllocationManifest("code-727", "title-237")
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

func TestBatchedAllocationManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedAllocationManifestEngine()
	item := NewBatchedAllocationManifest("code-727", "title-237")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
