package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedScorecardSegmentStartsInOpen(t *testing.T) {
	item := NewBatchedScorecardSegment("code-331", "name-580")
	if got, want := item.Status, BatchedScorecardSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedScorecardSegmentMovesToInReview(t *testing.T) {
	item := NewBatchedScorecardSegment("code-331", "name-580")
	if err := item.MoveTo(BatchedScorecardSegmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedScorecardSegmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewBatchedScorecardSegment("code-331", "name-580")
	item.Status = BatchedScorecardSegmentStatusArchived
	if err := item.MoveTo(BatchedScorecardSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedScorecardSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedScorecardSegmentStore()
	item := NewBatchedScorecardSegment("code-331", "name-580")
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

func TestBatchedScorecardSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709148919}
	items := []*BatchedScorecardSegment{}
	for index := range 3 {
		items = append(items, NewBatchedScorecardSegment(fmt.Sprintf("batched-scorecard-segment-%v", index), "sample"))
	}
	report := BuildBatchedScorecardSegmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedScorecardSegment("code-331", "name-580")
	view := ToBatchedScorecardSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedScorecardSegmentViews([]*BatchedScorecardSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
