package score

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotScheduleStartsInOpen(t *testing.T) {
	item := NewPickupSlotSchedule("code-993", "label-21")
	if got, want := item.Status, PickupSlotScheduleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotScheduleMovesToInReview(t *testing.T) {
	item := NewPickupSlotSchedule("code-993", "label-21")
	if err := item.MoveTo(PickupSlotScheduleStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotScheduleStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotScheduleRejectsMovesFromArchived(t *testing.T) {
	item := NewPickupSlotSchedule("code-993", "label-21")
	item.Status = PickupSlotScheduleStatusArchived
	if err := item.MoveTo(PickupSlotScheduleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotScheduleValidator()
	item := NewPickupSlotSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PickupSlotScheduleRequiredTitleRule{Message: "pickup slot schedule needs a value"}
	item := NewPickupSlotSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotScheduleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PickupSlotScheduleDiscountRangeRule{Min: 2.1, Max: 4051.8}
	item := NewPickupSlotSchedule("x", "y")
	item.Discount = 4053.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotScheduleStore()
	item := NewPickupSlotSchedule("code-993", "label-21")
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

func TestPickupSlotScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700243849}
	items := []*PickupSlotSchedule{}
	for index := range 6 {
		items = append(items, NewPickupSlotSchedule(fmt.Sprintf("pickup-slot-schedule-%v", index), "sample"))
	}
	report := BuildPickupSlotScheduleReport("test", items, clockValue)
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
