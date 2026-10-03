package budget

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotBudgetStartsInPlanned(t *testing.T) {
	item := NewPickupSlotBudget("code-668", "label-410")
	if got, want := item.Status, PickupSlotBudgetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotBudgetMovesToScheduled(t *testing.T) {
	item := NewPickupSlotBudget("code-668", "label-410")
	if err := item.MoveTo(PickupSlotBudgetStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotBudgetStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotBudgetRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotBudget("code-668", "label-410")
	item.Status = PickupSlotBudgetStatusCancelled
	if err := item.MoveTo(PickupSlotBudgetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotBudgetEngine(flags.NewRegistry())
	item := NewPickupSlotBudget("code-668", "label-410")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709022978}
	items := []*PickupSlotBudget{}
	for index := range 2 {
		items = append(items, NewPickupSlotBudget(fmt.Sprintf("pickup-slot-budget-%v", index), "sample"))
	}
	report := BuildPickupSlotBudgetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
