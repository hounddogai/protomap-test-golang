package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeClaimStartsInNew(t *testing.T) {
	item := NewDisputeClaim("code-818", "title-156")
	if got, want := item.Status, DisputeClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeClaimMovesToRunning(t *testing.T) {
	item := NewDisputeClaim("code-818", "title-156")
	if err := item.MoveTo(DisputeClaimStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeClaimStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewDisputeClaim("code-818", "title-156")
	item.Status = DisputeClaimStatusFailed
	if err := item.MoveTo(DisputeClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDisputeClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeClaimStore()
	item := NewDisputeClaim("code-818", "title-156")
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

func TestDisputeClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706097482}
	items := []*DisputeClaim{}
	for index := range 6 {
		items = append(items, NewDisputeClaim(fmt.Sprintf("dispute-claim-%v", index), "sample"))
	}
	report := BuildDisputeClaimReport("test", items, clockValue)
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

func TestDisputeClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeClaim("code-818", "title-156")
	view := ToDisputeClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeClaimViews([]*DisputeClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
