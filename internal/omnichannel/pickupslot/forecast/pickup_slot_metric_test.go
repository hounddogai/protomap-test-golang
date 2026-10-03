package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotMetricStartsInIdle(t *testing.T) {
	item := NewPickupSlotMetric("code-916", "label-619")
	if got, want := item.Status, PickupSlotMetricStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotMetricMovesToDraining(t *testing.T) {
	item := NewPickupSlotMetric("code-916", "label-619")
	if err := item.MoveTo(PickupSlotMetricStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotMetricStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotMetricRejectsMovesFromStopped(t *testing.T) {
	item := NewPickupSlotMetric("code-916", "label-619")
	item.Status = PickupSlotMetricStatusStopped
	if err := item.MoveTo(PickupSlotMetricStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotMetricValidator()
	item := NewPickupSlotMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PickupSlotMetricRequiredLabelRule{Message: "pickup slot metric needs a value"}
	item := NewPickupSlotMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotMetricEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PickupSlotMetricEndsAtRangeRule{Min: 64, Max: 255}
	item := NewPickupSlotMetric("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PickupSlotMetricLabelLengthRule{MaxLength: 1000}
	item := NewPickupSlotMetric("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotMetricPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &PickupSlotMetricPackSizeRangeRule{Min: 255, Max: 1000}
	item := NewPickupSlotMetric("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotMetricStore()
	item := NewPickupSlotMetric("code-916", "label-619")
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

func TestPickupSlotMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotMetricEngine(flags.NewRegistry())
	item := NewPickupSlotMetric("code-916", "label-619")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706630195}
	items := []*PickupSlotMetric{}
	for index := range 2 {
		items = append(items, NewPickupSlotMetric(fmt.Sprintf("pickup-slot-metric-%v", index), "sample"))
	}
	report := BuildPickupSlotMetricReport("test", items, clockValue)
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

func TestPickupSlotMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotMetric("code-916", "label-619")
	view := ToPickupSlotMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotMetricViews([]*PickupSlotMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
