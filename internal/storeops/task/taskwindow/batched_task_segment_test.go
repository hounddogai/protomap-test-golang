package taskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedTaskSegmentStartsInOpen(t *testing.T) {
	item := NewBatchedTaskSegment("code-232", "title-518")
	if got, want := item.Status, BatchedTaskSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedTaskSegmentMovesToInReview(t *testing.T) {
	item := NewBatchedTaskSegment("code-232", "title-518")
	if err := item.MoveTo(BatchedTaskSegmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedTaskSegmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedTaskSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewBatchedTaskSegment("code-232", "title-518")
	item.Status = BatchedTaskSegmentStatusArchived
	if err := item.MoveTo(BatchedTaskSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedTaskSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedTaskSegmentStore()
	item := NewBatchedTaskSegment("code-232", "title-518")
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

func TestBatchedTaskSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704024473}
	items := []*BatchedTaskSegment{}
	for index := range 4 {
		items = append(items, NewBatchedTaskSegment(fmt.Sprintf("batched-task-segment-%v", index), "sample"))
	}
	report := BuildBatchedTaskSegmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestBatchedTaskSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedTaskSegment("code-232", "title-518")
	view := ToBatchedTaskSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedTaskSegmentViews([]*BatchedTaskSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
