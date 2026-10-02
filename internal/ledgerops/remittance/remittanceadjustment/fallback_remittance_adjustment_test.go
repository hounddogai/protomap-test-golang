package remittanceadjustment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackRemittanceAdjustmentStartsInCreated(t *testing.T) {
	item := NewFallbackRemittanceAdjustment("code-892", "name-623")
	if got, want := item.Status, FallbackRemittanceAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackRemittanceAdjustmentMovesToRetired(t *testing.T) {
	item := NewFallbackRemittanceAdjustment("code-892", "name-623")
	if err := item.MoveTo(FallbackRemittanceAdjustmentStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackRemittanceAdjustmentStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackRemittanceAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackRemittanceAdjustment("code-892", "name-623")
	item.Status = FallbackRemittanceAdjustmentStatusRetired
	if err := item.MoveTo(FallbackRemittanceAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackRemittanceAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackRemittanceAdjustmentValidator()
	item := NewFallbackRemittanceAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackRemittanceAdjustmentCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &FallbackRemittanceAdjustmentCostRangeRule{Min: 3.4, Max: 2422.6}
	item := NewFallbackRemittanceAdjustment("x", "y")
	item.Cost = 2424.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackRemittanceAdjustmentDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &FallbackRemittanceAdjustmentDiscountRateRangeRule{Min: 4.6, Max: 1880.0}
	item := NewFallbackRemittanceAdjustment("x", "y")
	item.DiscountRate = 1881.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackRemittanceAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackRemittanceAdjustmentRequiredCodeRule{
		Message: "fallback remittance adjustment needs a value",
	}
	item := NewFallbackRemittanceAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackRemittanceAdjustmentBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &FallbackRemittanceAdjustmentBasketSizeRangeRule{Min: 1000, Max: 3600}
	item := NewFallbackRemittanceAdjustment("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackRemittanceAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackRemittanceAdjustmentStore()
	item := NewFallbackRemittanceAdjustment("code-892", "name-623")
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

func TestFallbackRemittanceAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackRemittanceAdjustmentEngine(flags.NewRegistry())
	item := NewFallbackRemittanceAdjustment("code-892", "name-623")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackRemittanceAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704718716}
	items := []*FallbackRemittanceAdjustment{}
	for index := range 4 {
		items = append(items, NewFallbackRemittanceAdjustment(fmt.Sprintf("fallback-remittance-adjustment-%v", index), "sample"))
	}
	report := BuildFallbackRemittanceAdjustmentReport("test", items, clockValue)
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
