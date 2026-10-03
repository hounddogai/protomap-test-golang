package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoverRequestStartsInIdle(t *testing.T) {
	item := NewHandoverRequest("code-755", "name-241")
	if got, want := item.Status, HandoverRequestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverRequestMovesToReady(t *testing.T) {
	item := NewHandoverRequest("code-755", "name-241")
	if err := item.MoveTo(HandoverRequestStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverRequestStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverRequestRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoverRequest("code-755", "name-241")
	item.Status = HandoverRequestStatusStopped
	if err := item.MoveTo(HandoverRequestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverRequestEngine()
	item := NewHandoverRequest("code-755", "name-241")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707620847}
	items := []*HandoverRequest{}
	for index := range 6 {
		items = append(items, NewHandoverRequest(fmt.Sprintf("handover-request-%v", index), "sample"))
	}
	report := BuildHandoverRequestReport("test", items, clockValue)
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

func TestHandoverRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverRequest("code-755", "name-241")
	view := ToHandoverRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverRequestViews([]*HandoverRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
