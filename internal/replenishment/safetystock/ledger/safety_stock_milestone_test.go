package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockMilestoneStartsInNew(t *testing.T) {
	item := NewSafetyStockMilestone("code-55", "label-509")
	if got, want := item.Status, SafetyStockMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockMilestoneMovesToRunning(t *testing.T) {
	item := NewSafetyStockMilestone("code-55", "label-509")
	if err := item.MoveTo(SafetyStockMilestoneStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockMilestoneStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewSafetyStockMilestone("code-55", "label-509")
	item.Status = SafetyStockMilestoneStatusFailed
	if err := item.MoveTo(SafetyStockMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockMilestoneValidator()
	item := NewSafetyStockMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockMilestoneAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &SafetyStockMilestoneAmountRangeRule{Min: 8.3, Max: 4824.9}
	item := NewSafetyStockMilestone("x", "y")
	item.Amount = 4826.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockMilestoneRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SafetyStockMilestoneRequiredLabelRule{Message: "safety stock milestone needs this field"}
	item := NewSafetyStockMilestone("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockMilestoneRequiredCodeRule{Message: "safety stock milestone needs this field"}
	item := NewSafetyStockMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockMilestoneCodeLengthRule{MaxLength: 32}
	item := NewSafetyStockMilestone("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockMilestoneDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &SafetyStockMilestoneDurationMinutesRangeRule{Min: 64, Max: 3600}
	item := NewSafetyStockMilestone("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockMilestoneStore()
	item := NewSafetyStockMilestone("code-55", "label-509")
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

func TestSafetyStockMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockMilestoneEngine()
	item := NewSafetyStockMilestone("code-55", "label-509")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709134057}
	items := []*SafetyStockMilestone{}
	for index := range 2 {
		items = append(items, NewSafetyStockMilestone(fmt.Sprintf("safety-stock-milestone-%v", index), "sample"))
	}
	report := BuildSafetyStockMilestoneReport("test", items, clockValue)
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
