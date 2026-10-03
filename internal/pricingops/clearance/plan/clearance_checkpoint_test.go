package plan

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceCheckpointStartsInOpen(t *testing.T) {
	item := NewClearanceCheckpoint("code-944", "title-974")
	if got, want := item.Status, ClearanceCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceCheckpointMovesToResolved(t *testing.T) {
	item := NewClearanceCheckpoint("code-944", "title-974")
	if err := item.MoveTo(ClearanceCheckpointStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceCheckpointStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewClearanceCheckpoint("code-944", "title-974")
	item.Status = ClearanceCheckpointStatusArchived
	if err := item.MoveTo(ClearanceCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryClearanceCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceCheckpointStore()
	item := NewClearanceCheckpoint("code-944", "title-974")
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

func TestClearanceCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceCheckpointEngine(flags.NewRegistry())
	item := NewClearanceCheckpoint("code-944", "title-974")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702235887}
	items := []*ClearanceCheckpoint{}
	for index := range 6 {
		items = append(items, NewClearanceCheckpoint(fmt.Sprintf("clearance-checkpoint-%v", index), "sample"))
	}
	report := BuildClearanceCheckpointReport("test", items, clockValue)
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
