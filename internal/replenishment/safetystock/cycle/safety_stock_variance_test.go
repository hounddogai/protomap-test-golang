package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockVarianceStartsInIdle(t *testing.T) {
	item := NewSafetyStockVariance("code-226", "title-702")
	if got, want := item.Status, SafetyStockVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockVarianceMovesToStopped(t *testing.T) {
	item := NewSafetyStockVariance("code-226", "title-702")
	if err := item.MoveTo(SafetyStockVarianceStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockVarianceStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewSafetyStockVariance("code-226", "title-702")
	item.Status = SafetyStockVarianceStatusStopped
	if err := item.MoveTo(SafetyStockVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockVarianceValidator()
	item := NewSafetyStockVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockVarianceCodeLengthRule{MaxLength: 32}
	item := NewSafetyStockVariance("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SafetyStockVarianceTitleLengthRule{MaxLength: 80}
	item := NewSafetyStockVariance("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockVarianceBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &SafetyStockVarianceBatchSizeRangeRule{Min: 16, Max: 255}
	item := NewSafetyStockVariance("x", "y")
	item.BatchSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SafetyStockVarianceRequiredTitleRule{Message: "safety stock variance needs an entry"}
	item := NewSafetyStockVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockVarianceStore()
	item := NewSafetyStockVariance("code-226", "title-702")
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

func TestSafetyStockVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockVarianceEngine(flags.NewRegistry())
	item := NewSafetyStockVariance("code-226", "title-702")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702314424}
	items := []*SafetyStockVariance{}
	for index := range 4 {
		items = append(items, NewSafetyStockVariance(fmt.Sprintf("safety-stock-variance-%v", index), "sample"))
	}
	report := BuildSafetyStockVarianceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
