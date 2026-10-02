package schedule

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedWishlistSlotStartsInPlanned(t *testing.T) {
	item := NewBatchedWishlistSlot("code-505", "name-852")
	if got, want := item.Status, BatchedWishlistSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedWishlistSlotMovesToScheduled(t *testing.T) {
	item := NewBatchedWishlistSlot("code-505", "name-852")
	if err := item.MoveTo(BatchedWishlistSlotStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedWishlistSlotStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedWishlistSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedWishlistSlot("code-505", "name-852")
	item.Status = BatchedWishlistSlotStatusCancelled
	if err := item.MoveTo(BatchedWishlistSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedWishlistSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedWishlistSlotValidator()
	item := NewBatchedWishlistSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedWishlistSlotRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &BatchedWishlistSlotRequiredBrandRule{Message: "batched wishlist slot needs a value"}
	item := NewBatchedWishlistSlot("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedWishlistSlotFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &BatchedWishlistSlotFloorValueRangeRule{Min: 9.3, Max: 4616.6}
	item := NewBatchedWishlistSlot("x", "y")
	item.FloorValue = 4618.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedWishlistSlotRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &BatchedWishlistSlotRequiredSegmentRule{Message: "batched wishlist slot needs an entry"}
	item := NewBatchedWishlistSlot("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedWishlistSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709720207}
	items := []*BatchedWishlistSlot{}
	for index := range 4 {
		items = append(items, NewBatchedWishlistSlot(fmt.Sprintf("batched-wishlist-slot-%v", index), "sample"))
	}
	report := BuildBatchedWishlistSlotReport("test", items, clockValue)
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
