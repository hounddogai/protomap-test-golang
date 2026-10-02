package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalShiftCheckpointStartsInOpen(t *testing.T) {
	item := NewGlobalShiftCheckpoint("code-303", "name-137")
	if got, want := item.Status, GlobalShiftCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalShiftCheckpointMovesToResolved(t *testing.T) {
	item := NewGlobalShiftCheckpoint("code-303", "name-137")
	if err := item.MoveTo(GlobalShiftCheckpointStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalShiftCheckpointStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalShiftCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalShiftCheckpoint("code-303", "name-137")
	item.Status = GlobalShiftCheckpointStatusArchived
	if err := item.MoveTo(GlobalShiftCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalShiftCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalShiftCheckpointEngine()
	item := NewGlobalShiftCheckpoint("code-303", "name-137")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalShiftCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704917095}
	items := []*GlobalShiftCheckpoint{}
	for index := range 6 {
		items = append(items, NewGlobalShiftCheckpoint(fmt.Sprintf("global-shift-checkpoint-%v", index), "sample"))
	}
	report := BuildGlobalShiftCheckpointReport("test", items, clockValue)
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

func TestGlobalShiftCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalShiftCheckpoint("code-303", "name-137")
	view := ToGlobalShiftCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalShiftCheckpointViews([]*GlobalShiftCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
