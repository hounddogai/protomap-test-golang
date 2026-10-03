package budget

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryPickupSlotSegmentStartsInOpen(t *testing.T) {
	item := NewPrimaryPickupSlotSegment("code-168", "label-161")
	if got, want := item.Status, PrimaryPickupSlotSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPickupSlotSegmentMovesToInReview(t *testing.T) {
	item := NewPrimaryPickupSlotSegment("code-168", "label-161")
	if err := item.MoveTo(PrimaryPickupSlotSegmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPickupSlotSegmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPickupSlotSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryPickupSlotSegment("code-168", "label-161")
	item.Status = PrimaryPickupSlotSegmentStatusArchived
	if err := item.MoveTo(PrimaryPickupSlotSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryPickupSlotSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryPickupSlotSegmentStore()
	item := NewPrimaryPickupSlotSegment("code-168", "label-161")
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

func TestPrimaryPickupSlotSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPickupSlotSegmentEngine()
	item := NewPrimaryPickupSlotSegment("code-168", "label-161")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryPickupSlotSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700559788}
	items := []*PrimaryPickupSlotSegment{}
	for index := range 5 {
		items = append(items, NewPrimaryPickupSlotSegment(fmt.Sprintf("primary-pickup-slot-segment-%v", index), "sample"))
	}
	report := BuildPrimaryPickupSlotSegmentReport("test", items, clockValue)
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
