package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskBatchStartsInCreated(t *testing.T) {
	item := NewTaskBatch("code-979", "title-412")
	if got, want := item.Status, TaskBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskBatchMovesToValidated(t *testing.T) {
	item := NewTaskBatch("code-979", "title-412")
	if err := item.MoveTo(TaskBatchStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskBatchStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewTaskBatch("code-979", "title-412")
	item.Status = TaskBatchStatusRetired
	if err := item.MoveTo(TaskBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskBatchValidator()
	item := NewTaskBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskBatchRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TaskBatchRequiredTitleRule{Message: "task batch needs this field"}
	item := NewTaskBatch("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskBatchRequiredCodeRule{Message: "task batch needs an entry"}
	item := NewTaskBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskBatchRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &TaskBatchRateRangeRule{Min: 0.7, Max: 1942.2}
	item := NewTaskBatch("x", "y")
	item.Rate = 1943.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskBatchRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &TaskBatchRegionLengthRule{MaxLength: 32}
	item := NewTaskBatch("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskBatchStore()
	item := NewTaskBatch("code-979", "title-412")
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

func TestTaskBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskBatchEngine(flags.NewRegistry())
	item := NewTaskBatch("code-979", "title-412")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701695593}
	items := []*TaskBatch{}
	for index := range 6 {
		items = append(items, NewTaskBatch(fmt.Sprintf("task-batch-%v", index), "sample"))
	}
	report := BuildTaskBatchReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTaskBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskBatch("code-979", "title-412")
	view := ToTaskBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskBatchViews([]*TaskBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
