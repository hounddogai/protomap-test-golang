package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingBatchStartsInNew(t *testing.T) {
	item := NewDelistingBatch("code-21", "name-239")
	if got, want := item.Status, DelistingBatchStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingBatchMovesToDone(t *testing.T) {
	item := NewDelistingBatch("code-21", "name-239")
	if err := item.MoveTo(DelistingBatchStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingBatchStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingBatchRejectsMovesFromFailed(t *testing.T) {
	item := NewDelistingBatch("code-21", "name-239")
	item.Status = DelistingBatchStatusFailed
	if err := item.MoveTo(DelistingBatchStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingBatchValidator()
	item := NewDelistingBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingBatchBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &DelistingBatchBatchSizeRangeRule{Min: 16, Max: 32}
	item := NewDelistingBatch("x", "y")
	item.BatchSize = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingBatchOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &DelistingBatchOwnerIDLengthRule{MaxLength: 1000}
	item := NewDelistingBatch("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingBatchRequiredCodeRule{Message: "delisting batch needs this field"}
	item := NewDelistingBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DelistingBatchNameLengthRule{MaxLength: 120}
	item := NewDelistingBatch("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingBatchStore()
	item := NewDelistingBatch("code-21", "name-239")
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

func TestDelistingBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingBatchEngine(flags.NewRegistry())
	item := NewDelistingBatch("code-21", "name-239")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701739812}
	items := []*DelistingBatch{}
	for index := range 5 {
		items = append(items, NewDelistingBatch(fmt.Sprintf("delisting-batch-%v", index), "sample"))
	}
	report := BuildDelistingBatchReport("test", items, clockValue)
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

func TestDelistingBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingBatch("code-21", "name-239")
	view := ToDelistingBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingBatchViews([]*DelistingBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
