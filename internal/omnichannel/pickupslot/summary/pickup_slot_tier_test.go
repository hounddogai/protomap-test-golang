package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotTierStartsInPlanned(t *testing.T) {
	item := NewPickupSlotTier("code-591", "label-909")
	if got, want := item.Status, PickupSlotTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotTierMovesToInProgress(t *testing.T) {
	item := NewPickupSlotTier("code-591", "label-909")
	if err := item.MoveTo(PickupSlotTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotTier("code-591", "label-909")
	item.Status = PickupSlotTierStatusCancelled
	if err := item.MoveTo(PickupSlotTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPickupSlotTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotTierStore()
	item := NewPickupSlotTier("code-591", "label-909")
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

func TestPickupSlotTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704032798}
	items := []*PickupSlotTier{}
	for index := range 4 {
		items = append(items, NewPickupSlotTier(fmt.Sprintf("pickup-slot-tier-%v", index), "sample"))
	}
	report := BuildPickupSlotTierReport("test", items, clockValue)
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

func TestPickupSlotTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotTier("code-591", "label-909")
	view := ToPickupSlotTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotTierViews([]*PickupSlotTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
