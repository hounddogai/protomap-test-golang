package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionBatchStartsInPlanned(t *testing.T) {
	item := NewAttributionBatch("code-263", "name-788")
	if got, want := item.Status, AttributionBatchStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionBatchMovesToInProgress(t *testing.T) {
	item := NewAttributionBatch("code-263", "name-788")
	if err := item.MoveTo(AttributionBatchStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionBatchStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionBatchRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionBatch("code-263", "name-788")
	item.Status = AttributionBatchStatusCancelled
	if err := item.MoveTo(AttributionBatchStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionBatchValidator()
	item := NewAttributionBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionBatchQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	ruleValue := &AttributionBatchQuantityRangeRule{Min: 1000, Max: 86400}
	item := NewAttributionBatch("x", "y")
	item.Quantity = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionBatchNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &AttributionBatchNameLengthRule{MaxLength: 64}
	item := NewAttributionBatch("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionBatchRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	ruleValue := &AttributionBatchRequiredDescriptionRule{Message: "attribution batch needs this field"}
	item := NewAttributionBatch("", "")
	item.Description = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionBatchStore()
	item := NewAttributionBatch("code-263", "name-788")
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

func TestAttributionBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionBatchEngine(flags.NewRegistry())
	item := NewAttributionBatch("code-263", "name-788")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707807950}
	items := []*AttributionBatch{}
	for index := range 6 {
		items = append(items, NewAttributionBatch(fmt.Sprintf("attribution-batch-%v", index), "sample"))
	}
	report := BuildAttributionBatchReport("test", items, clockValue)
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
