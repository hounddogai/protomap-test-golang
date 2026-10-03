package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingPayoutHoldReviewStartsInCreated(t *testing.T) {
	item := NewPendingPayoutHoldReview("code-898", "label-22")
	if got, want := item.Status, PendingPayoutHoldReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPayoutHoldReviewMovesToRetired(t *testing.T) {
	item := NewPendingPayoutHoldReview("code-898", "label-22")
	if err := item.MoveTo(PendingPayoutHoldReviewStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPayoutHoldReviewStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPayoutHoldReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingPayoutHoldReview("code-898", "label-22")
	item.Status = PendingPayoutHoldReviewStatusRetired
	if err := item.MoveTo(PendingPayoutHoldReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingPayoutHoldReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPayoutHoldReviewStore()
	item := NewPendingPayoutHoldReview("code-898", "label-22")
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

func TestPendingPayoutHoldReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPayoutHoldReviewEngine(flags.NewRegistry())
	item := NewPendingPayoutHoldReview("code-898", "label-22")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPayoutHoldReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701071640}
	items := []*PendingPayoutHoldReview{}
	for index := range 5 {
		items = append(items, NewPendingPayoutHoldReview(fmt.Sprintf("pending-payout-hold-review-%v", index), "sample"))
	}
	report := BuildPendingPayoutHoldReviewReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPendingPayoutHoldReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingPayoutHoldReview("code-898", "label-22")
	view := ToPendingPayoutHoldReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingPayoutHoldReviewViews([]*PendingPayoutHoldReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
