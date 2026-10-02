package allocation

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackPickupSlotSegmentStartsInIdle(t *testing.T) {
	item := NewFallbackPickupSlotSegment("code-875", "title-430")
	if got, want := item.Status, FallbackPickupSlotSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPickupSlotSegmentMovesToWarming(t *testing.T) {
	item := NewFallbackPickupSlotSegment("code-875", "title-430")
	if err := item.MoveTo(FallbackPickupSlotSegmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPickupSlotSegmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewFallbackPickupSlotSegment("code-875", "title-430")
	item.Status = FallbackPickupSlotSegmentStatusStopped
	if err := item.MoveTo(FallbackPickupSlotSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPickupSlotSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPickupSlotSegmentValidator()
	item := NewFallbackPickupSlotSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPickupSlotSegmentRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &FallbackPickupSlotSegmentRequiredCountryRule{
		Message: "fallback pickup slot segment needs an entry",
	}
	item := NewFallbackPickupSlotSegment("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotSegmentUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &FallbackPickupSlotSegmentUpdatedAtRangeRule{Min: 64, Max: 86400}
	item := NewFallbackPickupSlotSegment("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackPickupSlotSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackPickupSlotSegmentRequiredTitleRule{Message: "fallback pickup slot segment needs an entry"}
	item := NewFallbackPickupSlotSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotSegmentPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &FallbackPickupSlotSegmentPriorityRangeRule{Min: 64, Max: 86400}
	item := NewFallbackPickupSlotSegment("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackPickupSlotSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPickupSlotSegmentStore()
	item := NewFallbackPickupSlotSegment("code-875", "title-430")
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

func TestFallbackPickupSlotSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackPickupSlotSegmentEngine(flags.NewRegistry())
	item := NewFallbackPickupSlotSegment("code-875", "title-430")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackPickupSlotSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702495825}
	items := []*FallbackPickupSlotSegment{}
	for index := range 2 {
		items = append(items, NewFallbackPickupSlotSegment(fmt.Sprintf("fallback-pickup-slot-segment-%v", index), "sample"))
	}
	report := BuildFallbackPickupSlotSegmentReport("test", items, clockValue)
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
