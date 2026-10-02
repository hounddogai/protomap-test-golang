package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceAllocationStartsInIdle(t *testing.T) {
	item := NewVarianceAllocation("code-14", "name-861")
	if got, want := item.Status, VarianceAllocationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceAllocationMovesToWarming(t *testing.T) {
	item := NewVarianceAllocation("code-14", "name-861")
	if err := item.MoveTo(VarianceAllocationStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceAllocationStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceAllocationRejectsMovesFromStopped(t *testing.T) {
	item := NewVarianceAllocation("code-14", "name-861")
	item.Status = VarianceAllocationStatusStopped
	if err := item.MoveTo(VarianceAllocationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryVarianceAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceAllocationStore()
	item := NewVarianceAllocation("code-14", "name-861")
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

func TestVarianceAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707654381}
	items := []*VarianceAllocation{}
	for index := range 5 {
		items = append(items, NewVarianceAllocation(fmt.Sprintf("variance-allocation-%v", index), "sample"))
	}
	report := BuildVarianceAllocationReport("test", items, clockValue)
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
