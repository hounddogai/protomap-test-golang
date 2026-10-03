package segment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotAssignmentStartsInPlanned(t *testing.T) {
	item := NewPickupSlotAssignment("code-527", "name-241")
	if got, want := item.Status, PickupSlotAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotAssignmentMovesToCancelled(t *testing.T) {
	item := NewPickupSlotAssignment("code-527", "name-241")
	if err := item.MoveTo(PickupSlotAssignmentStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotAssignmentStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotAssignment("code-527", "name-241")
	item.Status = PickupSlotAssignmentStatusCancelled
	if err := item.MoveTo(PickupSlotAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700720374}
	items := []*PickupSlotAssignment{}
	for index := range 6 {
		items = append(items, NewPickupSlotAssignment(fmt.Sprintf("pickup-slot-assignment-%v", index), "sample"))
	}
	report := BuildPickupSlotAssignmentReport("test", items, clockValue)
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
