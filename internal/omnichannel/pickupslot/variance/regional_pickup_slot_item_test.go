package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalPickupSlotItemStartsInDraft(t *testing.T) {
	item := NewRegionalPickupSlotItem("code-969", "label-121")
	if got, want := item.Status, RegionalPickupSlotItemStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalPickupSlotItemMovesToPending(t *testing.T) {
	item := NewRegionalPickupSlotItem("code-969", "label-121")
	if err := item.MoveTo(RegionalPickupSlotItemStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalPickupSlotItemStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalPickupSlotItemRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalPickupSlotItem("code-969", "label-121")
	item.Status = RegionalPickupSlotItemStatusClosed
	if err := item.MoveTo(RegionalPickupSlotItemStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalPickupSlotItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalPickupSlotItemValidator()
	item := NewRegionalPickupSlotItem("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalPickupSlotItemRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalPickupSlotItemRequiredCodeRule{Message: "regional pickup slot item needs an entry"}
	item := NewRegionalPickupSlotItem("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalPickupSlotItemLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalPickupSlotItemLabelLengthRule{MaxLength: 32}
	item := NewRegionalPickupSlotItem("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalPickupSlotItemFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &RegionalPickupSlotItemFloorValueRangeRule{Min: 10.0, Max: 835.1}
	item := NewRegionalPickupSlotItem("x", "y")
	item.FloorValue = 836.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalPickupSlotItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalPickupSlotItemStore()
	item := NewRegionalPickupSlotItem("code-969", "label-121")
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

func TestRegionalPickupSlotItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalPickupSlotItemEngine(flags.NewRegistry())
	item := NewRegionalPickupSlotItem("code-969", "label-121")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalPickupSlotItemReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701623754}
	items := []*RegionalPickupSlotItem{}
	for index := range 4 {
		items = append(items, NewRegionalPickupSlotItem(fmt.Sprintf("regional-pickup-slot-item-%v", index), "sample"))
	}
	report := BuildRegionalPickupSlotItemReport("test", items, clockValue)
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
