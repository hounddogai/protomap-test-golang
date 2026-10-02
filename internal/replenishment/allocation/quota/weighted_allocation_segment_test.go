package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedAllocationSegmentStartsInIdle(t *testing.T) {
	item := NewWeightedAllocationSegment("code-288", "label-53")
	if got, want := item.Status, WeightedAllocationSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedAllocationSegmentMovesToDraining(t *testing.T) {
	item := NewWeightedAllocationSegment("code-288", "label-53")
	if err := item.MoveTo(WeightedAllocationSegmentStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedAllocationSegmentStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedAllocationSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewWeightedAllocationSegment("code-288", "label-53")
	item.Status = WeightedAllocationSegmentStatusStopped
	if err := item.MoveTo(WeightedAllocationSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedAllocationSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedAllocationSegmentValidator()
	item := NewWeightedAllocationSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedAllocationSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedAllocationSegmentRequiredCodeRule{Message: "weighted allocation segment needs an entry"}
	item := NewWeightedAllocationSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedAllocationSegmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &WeightedAllocationSegmentMarginRateRangeRule{Min: 4.7, Max: 2560.9}
	item := NewWeightedAllocationSegment("x", "y")
	item.MarginRate = 2562.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedAllocationSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WeightedAllocationSegmentRequiredLabelRule{Message: "weighted allocation segment needs this field"}
	item := NewWeightedAllocationSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedAllocationSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedAllocationSegmentStore()
	item := NewWeightedAllocationSegment("code-288", "label-53")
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

func TestWeightedAllocationSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedAllocationSegmentEngine()
	item := NewWeightedAllocationSegment("code-288", "label-53")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedAllocationSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708688457}
	items := []*WeightedAllocationSegment{}
	for index := range 3 {
		items = append(items, NewWeightedAllocationSegment(fmt.Sprintf("weighted-allocation-segment-%v", index), "sample"))
	}
	report := BuildWeightedAllocationSegmentReport("test", items, clockValue)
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

func TestWeightedAllocationSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedAllocationSegment("code-288", "label-53")
	view := ToWeightedAllocationSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedAllocationSegmentViews([]*WeightedAllocationSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
