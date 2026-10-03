package storeallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveShipFromStoreAllocationStartsInPlanned(t *testing.T) {
	item := NewAdaptiveShipFromStoreAllocation("code-768", "name-654")
	if got, want := item.Status, AdaptiveShipFromStoreAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveShipFromStoreAllocationMovesToCompleted(t *testing.T) {
	item := NewAdaptiveShipFromStoreAllocation("code-768", "name-654")
	if err := item.MoveTo(AdaptiveShipFromStoreAllocationStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveShipFromStoreAllocationStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveShipFromStoreAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewAdaptiveShipFromStoreAllocation("code-768", "name-654")
	item.Status = AdaptiveShipFromStoreAllocationStatusCancelled
	if err := item.MoveTo(AdaptiveShipFromStoreAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveShipFromStoreAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveShipFromStoreAllocationStore()
	item := NewAdaptiveShipFromStoreAllocation("code-768", "name-654")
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

func TestAdaptiveShipFromStoreAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707865730}
	items := []*AdaptiveShipFromStoreAllocation{}
	for index := range 5 {
		items = append(items, NewAdaptiveShipFromStoreAllocation(fmt.Sprintf("adaptive-ship-from-store-allocation-%v", index), "sample"))
	}
	report := BuildAdaptiveShipFromStoreAllocationReport("test", items, clockValue)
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

func TestAdaptiveShipFromStoreAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveShipFromStoreAllocation("code-768", "name-654")
	view := ToAdaptiveShipFromStoreAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveShipFromStoreAllocationViews([]*AdaptiveShipFromStoreAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
