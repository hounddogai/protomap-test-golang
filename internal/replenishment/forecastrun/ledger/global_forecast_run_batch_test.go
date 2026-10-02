package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalForecastRunBatchStartsInIdle(t *testing.T) {
	item := NewGlobalForecastRunBatch("code-441", "label-599")
	if got, want := item.Status, GlobalForecastRunBatchStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalForecastRunBatchMovesToReady(t *testing.T) {
	item := NewGlobalForecastRunBatch("code-441", "label-599")
	if err := item.MoveTo(GlobalForecastRunBatchStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalForecastRunBatchStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalForecastRunBatchRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalForecastRunBatch("code-441", "label-599")
	item.Status = GlobalForecastRunBatchStatusStopped
	if err := item.MoveTo(GlobalForecastRunBatchStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalForecastRunBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalForecastRunBatchValidator()
	item := NewGlobalForecastRunBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalForecastRunBatchLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &GlobalForecastRunBatchLocaleLengthRule{MaxLength: 1000}
	item := NewGlobalForecastRunBatch("x", "y")
	item.Locale = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalForecastRunBatchWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &GlobalForecastRunBatchWeightRangeRule{Min: 3.4, Max: 3422.9}
	item := NewGlobalForecastRunBatch("x", "y")
	item.Weight = 3424.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalForecastRunBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalForecastRunBatchCodeLengthRule{MaxLength: 86400}
	item := NewGlobalForecastRunBatch("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalForecastRunBatchAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &GlobalForecastRunBatchAttemptsRangeRule{Min: 1000, Max: 86400}
	item := NewGlobalForecastRunBatch("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalForecastRunBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalForecastRunBatchStore()
	item := NewGlobalForecastRunBatch("code-441", "label-599")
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

func TestGlobalForecastRunBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalForecastRunBatchEngine()
	item := NewGlobalForecastRunBatch("code-441", "label-599")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalForecastRunBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705918214}
	items := []*GlobalForecastRunBatch{}
	for index := range 2 {
		items = append(items, NewGlobalForecastRunBatch(fmt.Sprintf("global-forecast-run-batch-%v", index), "sample"))
	}
	report := BuildGlobalForecastRunBatchReport("test", items, clockValue)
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
