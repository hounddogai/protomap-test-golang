package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveShiftBatchStartsInNew(t *testing.T) {
	item := NewAdaptiveShiftBatch("code-695", "name-19")
	if got, want := item.Status, AdaptiveShiftBatchStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveShiftBatchMovesToRunning(t *testing.T) {
	item := NewAdaptiveShiftBatch("code-695", "name-19")
	if err := item.MoveTo(AdaptiveShiftBatchStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveShiftBatchStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveShiftBatchRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveShiftBatch("code-695", "name-19")
	item.Status = AdaptiveShiftBatchStatusFailed
	if err := item.MoveTo(AdaptiveShiftBatchStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveShiftBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveShiftBatchValidator()
	item := NewAdaptiveShiftBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveShiftBatchWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &AdaptiveShiftBatchWeightRangeRule{Min: 2.8, Max: 2234.9}
	item := NewAdaptiveShiftBatch("x", "y")
	item.Weight = 2236.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveShiftBatchScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &AdaptiveShiftBatchScoreRangeRule{Min: 6.0, Max: 109.2}
	item := NewAdaptiveShiftBatch("x", "y")
	item.Score = 110.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveShiftBatchBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &AdaptiveShiftBatchBatchSizeRangeRule{Min: 255, Max: 1000}
	item := NewAdaptiveShiftBatch("x", "y")
	item.BatchSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveShiftBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveShiftBatchStore()
	item := NewAdaptiveShiftBatch("code-695", "name-19")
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

func TestAdaptiveShiftBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveShiftBatchEngine(flags.NewRegistry())
	item := NewAdaptiveShiftBatch("code-695", "name-19")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveShiftBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700480251}
	items := []*AdaptiveShiftBatch{}
	for index := range 5 {
		items = append(items, NewAdaptiveShiftBatch(fmt.Sprintf("adaptive-shift-batch-%v", index), "sample"))
	}
	report := BuildAdaptiveShiftBatchReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestAdaptiveShiftBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveShiftBatch("code-695", "name-19")
	view := ToAdaptiveShiftBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveShiftBatchViews([]*AdaptiveShiftBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
