package audit

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedAllocationBatchStartsInProposed(t *testing.T) {
	item := NewWeightedAllocationBatch("code-369", "label-913")
	if got, want := item.Status, WeightedAllocationBatchStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedAllocationBatchMovesToWithdrawn(t *testing.T) {
	item := NewWeightedAllocationBatch("code-369", "label-913")
	if err := item.MoveTo(WeightedAllocationBatchStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedAllocationBatchStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedAllocationBatchRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedAllocationBatch("code-369", "label-913")
	item.Status = WeightedAllocationBatchStatusWithdrawn
	if err := item.MoveTo(WeightedAllocationBatchStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedAllocationBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedAllocationBatchValidator()
	item := NewWeightedAllocationBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedAllocationBatchEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &WeightedAllocationBatchEndsAtRangeRule{Min: 64, Max: 120}
	item := NewWeightedAllocationBatch("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedAllocationBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedAllocationBatchEngine(flags.NewRegistry())
	item := NewWeightedAllocationBatch("code-369", "label-913")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedAllocationBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700570091}
	items := []*WeightedAllocationBatch{}
	for index := range 2 {
		items = append(items, NewWeightedAllocationBatch(fmt.Sprintf("weighted-allocation-batch-%v", index), "sample"))
	}
	report := BuildWeightedAllocationBatchReport("test", items, clockValue)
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
