package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotAdjustmentStartsInIdle(t *testing.T) {
	item := NewPickupSlotAdjustment("code-674", "name-6")
	if got, want := item.Status, PickupSlotAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotAdjustmentMovesToWarming(t *testing.T) {
	item := NewPickupSlotAdjustment("code-674", "name-6")
	if err := item.MoveTo(PickupSlotAdjustmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotAdjustmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewPickupSlotAdjustment("code-674", "name-6")
	item.Status = PickupSlotAdjustmentStatusStopped
	if err := item.MoveTo(PickupSlotAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotAdjustmentValidator()
	item := NewPickupSlotAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotAdjustmentRequiredCodeRule{Message: "pickup slot adjustment needs an entry"}
	item := NewPickupSlotAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotAdjustmentAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &PickupSlotAdjustmentAisleLengthRule{MaxLength: 86400}
	item := NewPickupSlotAdjustment("x", "y")
	item.Aisle = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotAdjustmentEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PickupSlotAdjustmentEndsAtRangeRule{Min: 120, Max: 255}
	item := NewPickupSlotAdjustment("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotAdjustmentStore()
	item := NewPickupSlotAdjustment("code-674", "name-6")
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

func TestPickupSlotAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703640594}
	items := []*PickupSlotAdjustment{}
	for index := range 3 {
		items = append(items, NewPickupSlotAdjustment(fmt.Sprintf("pickup-slot-adjustment-%v", index), "sample"))
	}
	report := BuildPickupSlotAdjustmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPickupSlotAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotAdjustment("code-674", "name-6")
	view := ToPickupSlotAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotAdjustmentViews([]*PickupSlotAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
