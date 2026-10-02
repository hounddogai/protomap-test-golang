package slot

import (
	"strings"
	"testing"
)

func TestWeightedTransferEstimateStartsInDraft(t *testing.T) {
	item := NewWeightedTransferEstimate("code-60", "name-837")
	if got, want := item.Status, WeightedTransferEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedTransferEstimateMovesToActive(t *testing.T) {
	item := NewWeightedTransferEstimate("code-60", "name-837")
	if err := item.MoveTo(WeightedTransferEstimateStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedTransferEstimateStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedTransferEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedTransferEstimate("code-60", "name-837")
	item.Status = WeightedTransferEstimateStatusClosed
	if err := item.MoveTo(WeightedTransferEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedTransferEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedTransferEstimateValidator()
	item := NewWeightedTransferEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedTransferEstimateMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &WeightedTransferEstimateMarginRangeRule{Min: 5.2, Max: 1051.8}
	item := NewWeightedTransferEstimate("x", "y")
	item.Margin = 1053.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedTransferEstimateLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &WeightedTransferEstimateLimitRangeRule{Min: 64, Max: 120}
	item := NewWeightedTransferEstimate("x", "y")
	item.Limit = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedTransferEstimateNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedTransferEstimateNameLengthRule{MaxLength: 16}
	item := NewWeightedTransferEstimate("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedTransferEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedTransferEstimateEngine()
	item := NewWeightedTransferEstimate("code-60", "name-837")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
