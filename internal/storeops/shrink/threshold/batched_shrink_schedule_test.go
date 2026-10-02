package threshold

import (
	"strings"
	"testing"
)

func TestBatchedShrinkScheduleStartsInNew(t *testing.T) {
	item := NewBatchedShrinkSchedule("code-301", "title-487")
	if got, want := item.Status, BatchedShrinkScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedShrinkScheduleMovesToFailed(t *testing.T) {
	item := NewBatchedShrinkSchedule("code-301", "title-487")
	if err := item.MoveTo(BatchedShrinkScheduleStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedShrinkScheduleStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedShrinkScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedShrinkSchedule("code-301", "title-487")
	item.Status = BatchedShrinkScheduleStatusFailed
	if err := item.MoveTo(BatchedShrinkScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedShrinkScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedShrinkScheduleEngine()
	item := NewBatchedShrinkSchedule("code-301", "title-487")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedShrinkScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedShrinkSchedule("code-301", "title-487")
	view := ToBatchedShrinkScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedShrinkScheduleViews([]*BatchedShrinkSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
