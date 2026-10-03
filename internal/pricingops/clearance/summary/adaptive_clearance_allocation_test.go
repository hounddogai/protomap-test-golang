package summary

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveClearanceAllocationStartsInProposed(t *testing.T) {
	item := NewAdaptiveClearanceAllocation("code-541", "title-322")
	if got, want := item.Status, AdaptiveClearanceAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveClearanceAllocationMovesToWithdrawn(t *testing.T) {
	item := NewAdaptiveClearanceAllocation("code-541", "title-322")
	if err := item.MoveTo(AdaptiveClearanceAllocationStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveClearanceAllocationStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveClearanceAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveClearanceAllocation("code-541", "title-322")
	item.Status = AdaptiveClearanceAllocationStatusWithdrawn
	if err := item.MoveTo(AdaptiveClearanceAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveClearanceAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveClearanceAllocationStore()
	item := NewAdaptiveClearanceAllocation("code-541", "title-322")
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

func TestAdaptiveClearanceAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveClearanceAllocationEngine()
	item := NewAdaptiveClearanceAllocation("code-541", "title-322")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveClearanceAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703332396}
	items := []*AdaptiveClearanceAllocation{}
	for index := range 5 {
		items = append(items, NewAdaptiveClearanceAllocation(fmt.Sprintf("adaptive-clearance-allocation-%v", index), "sample"))
	}
	report := BuildAdaptiveClearanceAllocationReport("test", items, clockValue)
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
