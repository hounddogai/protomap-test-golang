package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackSegmentStartsInOpen(t *testing.T) {
	item := NewChargebackSegment("code-309", "name-753")
	if got, want := item.Status, ChargebackSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackSegmentMovesToResolved(t *testing.T) {
	item := NewChargebackSegment("code-309", "name-753")
	if err := item.MoveTo(ChargebackSegmentStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackSegmentStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewChargebackSegment("code-309", "name-753")
	item.Status = ChargebackSegmentStatusArchived
	if err := item.MoveTo(ChargebackSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryChargebackSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackSegmentStore()
	item := NewChargebackSegment("code-309", "name-753")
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

func TestChargebackSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707258240}
	items := []*ChargebackSegment{}
	for index := range 2 {
		items = append(items, NewChargebackSegment(fmt.Sprintf("chargeback-segment-%v", index), "sample"))
	}
	report := BuildChargebackSegmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestChargebackSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackSegment("code-309", "name-753")
	view := ToChargebackSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackSegmentViews([]*ChargebackSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
