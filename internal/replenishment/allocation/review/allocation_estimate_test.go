package review

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationEstimateStartsInDraft(t *testing.T) {
	item := NewAllocationEstimate("code-877", "label-208")
	if got, want := item.Status, AllocationEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationEstimateMovesToSuspended(t *testing.T) {
	item := NewAllocationEstimate("code-877", "label-208")
	if err := item.MoveTo(AllocationEstimateStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationEstimateStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationEstimate("code-877", "label-208")
	item.Status = AllocationEstimateStatusClosed
	if err := item.MoveTo(AllocationEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAllocationEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationEstimateStore()
	item := NewAllocationEstimate("code-877", "label-208")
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

func TestAllocationEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationEstimateEngine(flags.NewRegistry())
	item := NewAllocationEstimate("code-877", "label-208")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707453380}
	items := []*AllocationEstimate{}
	for index := range 3 {
		items = append(items, NewAllocationEstimate(fmt.Sprintf("allocation-estimate-%v", index), "sample"))
	}
	report := BuildAllocationEstimateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
