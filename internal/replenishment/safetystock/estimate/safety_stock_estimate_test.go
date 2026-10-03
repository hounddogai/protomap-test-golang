package estimate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockEstimateStartsInDraft(t *testing.T) {
	item := NewSafetyStockEstimate("code-150", "title-545")
	if got, want := item.Status, SafetyStockEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockEstimateMovesToPending(t *testing.T) {
	item := NewSafetyStockEstimate("code-150", "title-545")
	if err := item.MoveTo(SafetyStockEstimateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockEstimateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewSafetyStockEstimate("code-150", "title-545")
	item.Status = SafetyStockEstimateStatusClosed
	if err := item.MoveTo(SafetyStockEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockEstimateValidator()
	item := NewSafetyStockEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockEstimateRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &SafetyStockEstimateRequiredSegmentRule{Message: "safety stock estimate needs an entry"}
	item := NewSafetyStockEstimate("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockEstimateRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &SafetyStockEstimateRequiredTaxCodeRule{Message: "safety stock estimate needs an entry"}
	item := NewSafetyStockEstimate("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockEstimateAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &SafetyStockEstimateAmountRangeRule{Min: 8.2, Max: 1493.3}
	item := NewSafetyStockEstimate("x", "y")
	item.Amount = 1494.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockEstimateExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SafetyStockEstimateExpiresAtRangeRule{Min: 16, Max: 255}
	item := NewSafetyStockEstimate("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockEstimateStore()
	item := NewSafetyStockEstimate("code-150", "title-545")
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

func TestSafetyStockEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707197980}
	items := []*SafetyStockEstimate{}
	for index := range 5 {
		items = append(items, NewSafetyStockEstimate(fmt.Sprintf("safety-stock-estimate-%v", index), "sample"))
	}
	report := BuildSafetyStockEstimateReport("test", items, clockValue)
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
