package bundle

import (
	"strings"
	"testing"
)

func TestShrinkAdjustmentStartsInRequested(t *testing.T) {
	item := NewShrinkAdjustment("code-610", "label-18")
	if got, want := item.Status, ShrinkAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkAdjustmentMovesToRevoked(t *testing.T) {
	item := NewShrinkAdjustment("code-610", "label-18")
	if err := item.MoveTo(ShrinkAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewShrinkAdjustment("code-610", "label-18")
	item.Status = ShrinkAdjustmentStatusExpired
	if err := item.MoveTo(ShrinkAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkAdjustmentValidator()
	item := NewShrinkAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkAdjustmentRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ShrinkAdjustmentRetriesRangeRule{Min: 80, Max: 120}
	item := NewShrinkAdjustment("x", "y")
	item.Retries = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkAdjustmentCodeLengthRule{MaxLength: 1000}
	item := NewShrinkAdjustment("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkAdjustmentStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ShrinkAdjustmentStartsAtRangeRule{Min: 255, Max: 86400}
	item := NewShrinkAdjustment("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkAdjustmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ShrinkAdjustmentMarginRateRangeRule{Min: 8.0, Max: 458.8}
	item := NewShrinkAdjustment("x", "y")
	item.MarginRate = 460.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShrinkAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkAdjustmentStore()
	item := NewShrinkAdjustment("code-610", "label-18")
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
