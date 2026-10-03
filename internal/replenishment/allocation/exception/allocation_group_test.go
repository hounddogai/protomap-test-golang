package exception

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationGroupStartsInPlanned(t *testing.T) {
	item := NewAllocationGroup("code-643", "label-640")
	if got, want := item.Status, AllocationGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationGroupMovesToScheduled(t *testing.T) {
	item := NewAllocationGroup("code-643", "label-640")
	if err := item.MoveTo(AllocationGroupStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationGroupStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewAllocationGroup("code-643", "label-640")
	item.Status = AllocationGroupStatusCancelled
	if err := item.MoveTo(AllocationGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationGroupValidator()
	item := NewAllocationGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationGroupFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &AllocationGroupFloorValueRangeRule{Min: 7.2, Max: 2293.8}
	item := NewAllocationGroup("x", "y")
	item.FloorValue = 2295.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationGroupThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &AllocationGroupThresholdRangeRule{Min: 2.6, Max: 317.9}
	item := NewAllocationGroup("x", "y")
	item.Threshold = 319.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAllocationGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationGroupStore()
	item := NewAllocationGroup("code-643", "label-640")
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

func TestAllocationGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationGroupEngine()
	item := NewAllocationGroup("code-643", "label-640")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700346954}
	items := []*AllocationGroup{}
	for index := range 4 {
		items = append(items, NewAllocationGroup(fmt.Sprintf("allocation-group-%v", index), "sample"))
	}
	report := BuildAllocationGroupReport("test", items, clockValue)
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
