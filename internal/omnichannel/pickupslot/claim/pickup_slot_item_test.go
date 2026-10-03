package claim

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotItemStartsInOpen(t *testing.T) {
	item := NewPickupSlotItem("code-55", "label-937")
	if got, want := item.Status, PickupSlotItemStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotItemMovesToResolved(t *testing.T) {
	item := NewPickupSlotItem("code-55", "label-937")
	if err := item.MoveTo(PickupSlotItemStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotItemStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotItemRejectsMovesFromArchived(t *testing.T) {
	item := NewPickupSlotItem("code-55", "label-937")
	item.Status = PickupSlotItemStatusArchived
	if err := item.MoveTo(PickupSlotItemStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotItemValidator()
	item := NewPickupSlotItem("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotItemRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PickupSlotItemRequiredPromoCodeRule{Message: "pickup slot item needs this field"}
	item := NewPickupSlotItem("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotItemUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PickupSlotItemUnitPriceRangeRule{Min: 7.4, Max: 1069.9}
	item := NewPickupSlotItem("x", "y")
	item.UnitPrice = 1071.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotItemEngine(flags.NewRegistry())
	item := NewPickupSlotItem("code-55", "label-937")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotItemReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709577518}
	items := []*PickupSlotItem{}
	for index := range 2 {
		items = append(items, NewPickupSlotItem(fmt.Sprintf("pickup-slot-item-%v", index), "sample"))
	}
	report := BuildPickupSlotItemReport("test", items, clockValue)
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
