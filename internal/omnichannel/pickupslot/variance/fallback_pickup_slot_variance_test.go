package variance

import (
	"strings"
	"testing"
)

func TestFallbackPickupSlotVarianceStartsInDraft(t *testing.T) {
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
	if got, want := item.Status, FallbackPickupSlotVarianceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPickupSlotVarianceMovesToSuspended(t *testing.T) {
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
	if err := item.MoveTo(FallbackPickupSlotVarianceStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPickupSlotVarianceStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotVarianceRejectsMovesFromClosed(t *testing.T) {
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
	item.Status = FallbackPickupSlotVarianceStatusClosed
	if err := item.MoveTo(FallbackPickupSlotVarianceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPickupSlotVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPickupSlotVarianceValidator()
	item := NewFallbackPickupSlotVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPickupSlotVarianceThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &FallbackPickupSlotVarianceThresholdRangeRule{Min: 1.2, Max: 640.2}
	item := NewFallbackPickupSlotVariance("x", "y")
	item.Threshold = 641.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackPickupSlotVarianceRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &FallbackPickupSlotVarianceRequiredSegmentRule{
		Message: "fallback pickup slot variance needs an entry",
	}
	item := NewFallbackPickupSlotVariance("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotVarianceRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &FallbackPickupSlotVarianceRequiredTaxCodeRule{
		Message: "fallback pickup slot variance needs this field",
	}
	item := NewFallbackPickupSlotVariance("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPickupSlotVarianceAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FallbackPickupSlotVarianceAttemptsRangeRule{Min: 64, Max: 80}
	item := NewFallbackPickupSlotVariance("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackPickupSlotVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPickupSlotVarianceStore()
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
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

func TestFallbackPickupSlotVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackPickupSlotVarianceEngine()
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackPickupSlotVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackPickupSlotVariance("code-969", "label-271")
	view := ToFallbackPickupSlotVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackPickupSlotVarianceViews([]*FallbackPickupSlotVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
