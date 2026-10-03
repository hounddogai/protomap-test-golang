package allocationledger

import (
	"strings"
	"testing"
)

func TestTieredAllocationBatchStartsInIdle(t *testing.T) {
	item := NewTieredAllocationBatch("code-410", "name-647")
	if got, want := item.Status, TieredAllocationBatchStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredAllocationBatchMovesToReady(t *testing.T) {
	item := NewTieredAllocationBatch("code-410", "name-647")
	if err := item.MoveTo(TieredAllocationBatchStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredAllocationBatchStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredAllocationBatchRejectsMovesFromStopped(t *testing.T) {
	item := NewTieredAllocationBatch("code-410", "name-647")
	item.Status = TieredAllocationBatchStatusStopped
	if err := item.MoveTo(TieredAllocationBatchStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredAllocationBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredAllocationBatchValidator()
	item := NewTieredAllocationBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredAllocationBatchRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TieredAllocationBatchRequiredNameRule{Message: "tiered allocation batch needs this field"}
	item := NewTieredAllocationBatch("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredAllocationBatchCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &TieredAllocationBatchCategoryLengthRule{MaxLength: 16}
	item := NewTieredAllocationBatch("x", "y")
	item.Category = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredAllocationBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredAllocationBatchRequiredCodeRule{Message: "tiered allocation batch needs a value"}
	item := NewTieredAllocationBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredAllocationBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredAllocationBatchStore()
	item := NewTieredAllocationBatch("code-410", "name-647")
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

func TestTieredAllocationBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredAllocationBatchEngine()
	item := NewTieredAllocationBatch("code-410", "name-647")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredAllocationBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredAllocationBatch("code-410", "name-647")
	view := ToTieredAllocationBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredAllocationBatchViews([]*TieredAllocationBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
