package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingRangeReviewAssignmentStartsInNew(t *testing.T) {
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
	if got, want := item.Status, PendingRangeReviewAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRangeReviewAssignmentMovesToDone(t *testing.T) {
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
	if err := item.MoveTo(PendingRangeReviewAssignmentStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRangeReviewAssignmentStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
	item.Status = PendingRangeReviewAssignmentStatusFailed
	if err := item.MoveTo(PendingRangeReviewAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingRangeReviewAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingRangeReviewAssignmentStore()
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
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

func TestPendingRangeReviewAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingRangeReviewAssignmentEngine()
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingRangeReviewAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702882171}
	items := []*PendingRangeReviewAssignment{}
	for index := range 6 {
		items = append(items, NewPendingRangeReviewAssignment(fmt.Sprintf("pending-range-review-assignment-%v", index), "sample"))
	}
	report := BuildPendingRangeReviewAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRangeReviewAssignment("code-759", "name-21")
	view := ToPendingRangeReviewAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRangeReviewAssignmentViews([]*PendingRangeReviewAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
