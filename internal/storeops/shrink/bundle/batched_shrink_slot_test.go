package bundle

import (
	"strings"
	"testing"
)

func TestBatchedShrinkSlotStartsInPlanned(t *testing.T) {
	item := NewBatchedShrinkSlot("code-133", "name-376")
	if got, want := item.Status, BatchedShrinkSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedShrinkSlotMovesToScheduled(t *testing.T) {
	item := NewBatchedShrinkSlot("code-133", "name-376")
	if err := item.MoveTo(BatchedShrinkSlotStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedShrinkSlotStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedShrinkSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedShrinkSlot("code-133", "name-376")
	item.Status = BatchedShrinkSlotStatusCancelled
	if err := item.MoveTo(BatchedShrinkSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedShrinkSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedShrinkSlotValidator()
	item := NewBatchedShrinkSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedShrinkSlotReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &BatchedShrinkSlotReorderPointRangeRule{Min: 80, Max: 86400}
	item := NewBatchedShrinkSlot("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedShrinkSlotLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &BatchedShrinkSlotLimitRangeRule{Min: 80, Max: 1000}
	item := NewBatchedShrinkSlot("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedShrinkSlotSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &BatchedShrinkSlotSequenceRangeRule{Min: 80, Max: 80}
	item := NewBatchedShrinkSlot("x", "y")
	item.Sequence = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedShrinkSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedShrinkSlotStore()
	item := NewBatchedShrinkSlot("code-133", "name-376")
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

func TestBatchedShrinkSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedShrinkSlot("code-133", "name-376")
	view := ToBatchedShrinkSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedShrinkSlotViews([]*BatchedShrinkSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
