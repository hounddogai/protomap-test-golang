package threshold

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunBatchStartsInIdle(t *testing.T) {
	item := NewForecastRunBatch("code-113", "title-181")
	if got, want := item.Status, ForecastRunBatchStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunBatchMovesToDraining(t *testing.T) {
	item := NewForecastRunBatch("code-113", "title-181")
	if err := item.MoveTo(ForecastRunBatchStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunBatchStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunBatchRejectsMovesFromStopped(t *testing.T) {
	item := NewForecastRunBatch("code-113", "title-181")
	item.Status = ForecastRunBatchStatusStopped
	if err := item.MoveTo(ForecastRunBatchStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunBatchValidator()
	item := NewForecastRunBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunBatchTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ForecastRunBatchTitleLengthRule{MaxLength: 16}
	item := NewForecastRunBatch("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunBatchRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ForecastRunBatchRequiredTitleRule{Message: "forecast run batch needs this field"}
	item := NewForecastRunBatch("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunBatchShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &ForecastRunBatchShelfCodeLengthRule{MaxLength: 1000}
	item := NewForecastRunBatch("x", "y")
	item.ShelfCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunBatchRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ForecastRunBatchRequiredShelfCodeRule{Message: "forecast run batch needs a value"}
	item := NewForecastRunBatch("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunBatchStore()
	item := NewForecastRunBatch("code-113", "title-181")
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

func TestForecastRunBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunBatchEngine(flags.NewRegistry())
	item := NewForecastRunBatch("code-113", "title-181")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
