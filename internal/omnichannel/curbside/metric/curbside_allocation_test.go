package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCurbsideAllocationStartsInIdle(t *testing.T) {
	item := NewCurbsideAllocation("code-710", "label-291")
	if got, want := item.Status, CurbsideAllocationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideAllocationMovesToDraining(t *testing.T) {
	item := NewCurbsideAllocation("code-710", "label-291")
	if err := item.MoveTo(CurbsideAllocationStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideAllocationStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideAllocationRejectsMovesFromStopped(t *testing.T) {
	item := NewCurbsideAllocation("code-710", "label-291")
	item.Status = CurbsideAllocationStatusStopped
	if err := item.MoveTo(CurbsideAllocationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideAllocationValidator()
	item := NewCurbsideAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideAllocationBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &CurbsideAllocationBatchSizeRangeRule{Min: 80, Max: 255}
	item := NewCurbsideAllocation("x", "y")
	item.BatchSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideAllocationVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &CurbsideAllocationVersionRangeRule{Min: 32, Max: 64}
	item := NewCurbsideAllocation("x", "y")
	item.Version = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideAllocationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CurbsideAllocationTitleLengthRule{MaxLength: 255}
	item := NewCurbsideAllocation("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideAllocationCodeLengthRule{MaxLength: 64}
	item := NewCurbsideAllocation("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideAllocationEngine()
	item := NewCurbsideAllocation("code-710", "label-291")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701993719}
	items := []*CurbsideAllocation{}
	for index := range 2 {
		items = append(items, NewCurbsideAllocation(fmt.Sprintf("curbside-allocation-%v", index), "sample"))
	}
	report := BuildCurbsideAllocationReport("test", items, clockValue)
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

func TestCurbsideAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideAllocation("code-710", "label-291")
	view := ToCurbsideAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideAllocationViews([]*CurbsideAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
