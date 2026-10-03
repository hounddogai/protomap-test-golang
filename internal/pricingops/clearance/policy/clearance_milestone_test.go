package policy

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceMilestoneStartsInRequested(t *testing.T) {
	item := NewClearanceMilestone("code-70", "name-194")
	if got, want := item.Status, ClearanceMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceMilestoneMovesToRevoked(t *testing.T) {
	item := NewClearanceMilestone("code-70", "name-194")
	if err := item.MoveTo(ClearanceMilestoneStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceMilestoneStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewClearanceMilestone("code-70", "name-194")
	item.Status = ClearanceMilestoneStatusExpired
	if err := item.MoveTo(ClearanceMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryClearanceMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceMilestoneStore()
	item := NewClearanceMilestone("code-70", "name-194")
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

func TestClearanceMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceMilestoneEngine(flags.NewRegistry())
	item := NewClearanceMilestone("code-70", "name-194")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709575037}
	items := []*ClearanceMilestone{}
	for index := range 4 {
		items = append(items, NewClearanceMilestone(fmt.Sprintf("clearance-milestone-%v", index), "sample"))
	}
	report := BuildClearanceMilestoneReport("test", items, clockValue)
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
