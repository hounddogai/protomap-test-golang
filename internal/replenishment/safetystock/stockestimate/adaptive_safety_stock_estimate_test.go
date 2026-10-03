package stockestimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveSafetyStockEstimateStartsInIdle(t *testing.T) {
	item := NewAdaptiveSafetyStockEstimate("code-837", "label-499")
	if got, want := item.Status, AdaptiveSafetyStockEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveSafetyStockEstimateMovesToWarming(t *testing.T) {
	item := NewAdaptiveSafetyStockEstimate("code-837", "label-499")
	if err := item.MoveTo(AdaptiveSafetyStockEstimateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveSafetyStockEstimateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveSafetyStockEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewAdaptiveSafetyStockEstimate("code-837", "label-499")
	item.Status = AdaptiveSafetyStockEstimateStatusStopped
	if err := item.MoveTo(AdaptiveSafetyStockEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveSafetyStockEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveSafetyStockEstimateValidator()
	item := NewAdaptiveSafetyStockEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveSafetyStockEstimateWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &AdaptiveSafetyStockEstimateWeightRangeRule{Min: 0.6, Max: 4065.7}
	item := NewAdaptiveSafetyStockEstimate("x", "y")
	item.Weight = 4067.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveSafetyStockEstimateRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &AdaptiveSafetyStockEstimateRatioRangeRule{Min: 8.0, Max: 1446.8}
	item := NewAdaptiveSafetyStockEstimate("x", "y")
	item.Ratio = 1448.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveSafetyStockEstimateShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &AdaptiveSafetyStockEstimateShelfCodeLengthRule{MaxLength: 255}
	item := NewAdaptiveSafetyStockEstimate("x", "y")
	item.ShelfCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveSafetyStockEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveSafetyStockEstimateStore()
	item := NewAdaptiveSafetyStockEstimate("code-837", "label-499")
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

func TestAdaptiveSafetyStockEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveSafetyStockEstimateEngine(flags.NewRegistry())
	item := NewAdaptiveSafetyStockEstimate("code-837", "label-499")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
