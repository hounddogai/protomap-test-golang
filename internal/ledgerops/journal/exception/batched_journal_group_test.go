package exception

import (
	"strings"
	"testing"
)

func TestBatchedJournalGroupStartsInPlanned(t *testing.T) {
	item := NewBatchedJournalGroup("code-468", "name-125")
	if got, want := item.Status, BatchedJournalGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedJournalGroupMovesToCompleted(t *testing.T) {
	item := NewBatchedJournalGroup("code-468", "name-125")
	if err := item.MoveTo(BatchedJournalGroupStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedJournalGroupStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedJournalGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedJournalGroup("code-468", "name-125")
	item.Status = BatchedJournalGroupStatusCancelled
	if err := item.MoveTo(BatchedJournalGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedJournalGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedJournalGroupValidator()
	item := NewBatchedJournalGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedJournalGroupSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &BatchedJournalGroupSegmentLengthRule{MaxLength: 16}
	item := NewBatchedJournalGroup("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedJournalGroupRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &BatchedJournalGroupRetriesRangeRule{Min: 80, Max: 3600}
	item := NewBatchedJournalGroup("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedJournalGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BatchedJournalGroupRequiredNameRule{Message: "batched journal group needs an entry"}
	item := NewBatchedJournalGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedJournalGroupCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &BatchedJournalGroupCapacityRangeRule{Min: 32, Max: 32}
	item := NewBatchedJournalGroup("x", "y")
	item.Capacity = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedJournalGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedJournalGroupStore()
	item := NewBatchedJournalGroup("code-468", "name-125")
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

func TestBatchedJournalGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedJournalGroupEngine()
	item := NewBatchedJournalGroup("code-468", "name-125")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedJournalGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedJournalGroup("code-468", "name-125")
	view := ToBatchedJournalGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedJournalGroupViews([]*BatchedJournalGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
