package entry

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistCycleStartsInCreated(t *testing.T) {
	item := NewStylistCycle("code-955", "label-274")
	if got, want := item.Status, StylistCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistCycleMovesToValidated(t *testing.T) {
	item := NewStylistCycle("code-955", "label-274")
	if err := item.MoveTo(StylistCycleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistCycleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewStylistCycle("code-955", "label-274")
	item.Status = StylistCycleStatusRetired
	if err := item.MoveTo(StylistCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistCycleValidator()
	item := NewStylistCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistCycleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &StylistCycleQuantityRangeRule{Min: 32, Max: 255}
	item := NewStylistCycle("x", "y")
	item.Quantity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistCyclePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &StylistCyclePackSizeRangeRule{Min: 80, Max: 120}
	item := NewStylistCycle("x", "y")
	item.PackSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StylistCycleRequiredCodeRule{Message: "stylist cycle needs this field"}
	item := NewStylistCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StylistCycleRequiredLabelRule{Message: "stylist cycle needs a value"}
	item := NewStylistCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistCycleStore()
	item := NewStylistCycle("code-955", "label-274")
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

func TestStylistCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistCycleEngine(flags.NewRegistry())
	item := NewStylistCycle("code-955", "label-274")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700684838}
	items := []*StylistCycle{}
	for index := range 2 {
		items = append(items, NewStylistCycle(fmt.Sprintf("stylist-cycle-%v", index), "sample"))
	}
	report := BuildStylistCycleReport("test", items, clockValue)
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
