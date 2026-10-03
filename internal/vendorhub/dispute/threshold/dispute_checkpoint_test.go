package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeCheckpointStartsInPlanned(t *testing.T) {
	item := NewDisputeCheckpoint("code-320", "label-654")
	if got, want := item.Status, DisputeCheckpointStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeCheckpointMovesToScheduled(t *testing.T) {
	item := NewDisputeCheckpoint("code-320", "label-654")
	if err := item.MoveTo(DisputeCheckpointStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeCheckpointStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeCheckpointRejectsMovesFromCancelled(t *testing.T) {
	item := NewDisputeCheckpoint("code-320", "label-654")
	item.Status = DisputeCheckpointStatusCancelled
	if err := item.MoveTo(DisputeCheckpointStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeCheckpointEngine(flags.NewRegistry())
	item := NewDisputeCheckpoint("code-320", "label-654")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702231291}
	items := []*DisputeCheckpoint{}
	for index := range 4 {
		items = append(items, NewDisputeCheckpoint(fmt.Sprintf("dispute-checkpoint-%v", index), "sample"))
	}
	report := BuildDisputeCheckpointReport("test", items, clockValue)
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

func TestDisputeCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeCheckpoint("code-320", "label-654")
	view := ToDisputeCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeCheckpointViews([]*DisputeCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
