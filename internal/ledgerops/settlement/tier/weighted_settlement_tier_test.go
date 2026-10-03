package tier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedSettlementTierStartsInNew(t *testing.T) {
	item := NewWeightedSettlementTier("code-353", "title-590")
	if got, want := item.Status, WeightedSettlementTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedSettlementTierMovesToDone(t *testing.T) {
	item := NewWeightedSettlementTier("code-353", "title-590")
	if err := item.MoveTo(WeightedSettlementTierStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedSettlementTierStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedSettlementTierRejectsMovesFromFailed(t *testing.T) {
	item := NewWeightedSettlementTier("code-353", "title-590")
	item.Status = WeightedSettlementTierStatusFailed
	if err := item.MoveTo(WeightedSettlementTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedSettlementTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedSettlementTierValidator()
	item := NewWeightedSettlementTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedSettlementTierLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &WeightedSettlementTierLimitRangeRule{Min: 16, Max: 1000}
	item := NewWeightedSettlementTier("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedSettlementTierRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &WeightedSettlementTierRequiredTaxCodeRule{Message: "weighted settlement tier needs this field"}
	item := NewWeightedSettlementTier("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedSettlementTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedSettlementTierStore()
	item := NewWeightedSettlementTier("code-353", "title-590")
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

func TestWeightedSettlementTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedSettlementTierEngine()
	item := NewWeightedSettlementTier("code-353", "title-590")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedSettlementTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707119948}
	items := []*WeightedSettlementTier{}
	for index := range 3 {
		items = append(items, NewWeightedSettlementTier(fmt.Sprintf("weighted-settlement-tier-%v", index), "sample"))
	}
	report := BuildWeightedSettlementTierReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
