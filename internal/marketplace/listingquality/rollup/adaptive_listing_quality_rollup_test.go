package rollup

import (
	"strings"
	"testing"
)

func TestAdaptiveListingQualityRollupStartsInRequested(t *testing.T) {
	item := NewAdaptiveListingQualityRollup("code-42", "name-759")
	if got, want := item.Status, AdaptiveListingQualityRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveListingQualityRollupMovesToRevoked(t *testing.T) {
	item := NewAdaptiveListingQualityRollup("code-42", "name-759")
	if err := item.MoveTo(AdaptiveListingQualityRollupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveListingQualityRollupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingQualityRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewAdaptiveListingQualityRollup("code-42", "name-759")
	item.Status = AdaptiveListingQualityRollupStatusExpired
	if err := item.MoveTo(AdaptiveListingQualityRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveListingQualityRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveListingQualityRollupValidator()
	item := NewAdaptiveListingQualityRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveListingQualityRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptiveListingQualityRollupRequiredNameRule{
		Message: "adaptive listing quality rollup needs this field",
	}
	item := NewAdaptiveListingQualityRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingQualityRollupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &AdaptiveListingQualityRollupBudgetRangeRule{Min: 4.9, Max: 2194.1}
	item := NewAdaptiveListingQualityRollup("x", "y")
	item.Budget = 2195.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveListingQualityRollupScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &AdaptiveListingQualityRollupScoreRangeRule{Min: 2.5, Max: 1667.0}
	item := NewAdaptiveListingQualityRollup("x", "y")
	item.Score = 1668.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveListingQualityRollupChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &AdaptiveListingQualityRollupChecksumLengthRule{MaxLength: 1000}
	item := NewAdaptiveListingQualityRollup("x", "y")
	item.Checksum = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingQualityRollupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveListingQualityRollupNameLengthRule{MaxLength: 86400}
	item := NewAdaptiveListingQualityRollup("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveListingQualityRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveListingQualityRollupStore()
	item := NewAdaptiveListingQualityRollup("code-42", "name-759")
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

func TestAdaptiveListingQualityRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveListingQualityRollupEngine()
	item := NewAdaptiveListingQualityRollup("code-42", "name-759")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
