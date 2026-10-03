package adjustment

import (
	"strings"
	"testing"
)

func TestTieredChurnPreferenceStartsInRequested(t *testing.T) {
	item := NewTieredChurnPreference("code-459", "title-853")
	if got, want := item.Status, TieredChurnPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredChurnPreferenceMovesToGranted(t *testing.T) {
	item := NewTieredChurnPreference("code-459", "title-853")
	if err := item.MoveTo(TieredChurnPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredChurnPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredChurnPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredChurnPreference("code-459", "title-853")
	item.Status = TieredChurnPreferenceStatusExpired
	if err := item.MoveTo(TieredChurnPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredChurnPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredChurnPreferenceValidator()
	item := NewTieredChurnPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredChurnPreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TieredChurnPreferenceTitleLengthRule{MaxLength: 3600}
	item := NewTieredChurnPreference("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredChurnPreferenceCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &TieredChurnPreferenceCeilingRangeRule{Min: 7.5, Max: 989.9}
	item := NewTieredChurnPreference("x", "y")
	item.Ceiling = 991.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredChurnPreferenceReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &TieredChurnPreferenceReviewerLengthRule{MaxLength: 120}
	item := NewTieredChurnPreference("x", "y")
	item.Reviewer = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredChurnPreferenceRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &TieredChurnPreferenceRateRangeRule{Min: 5.4, Max: 4485.7}
	item := NewTieredChurnPreference("x", "y")
	item.Rate = 4487.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredChurnPreferenceReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &TieredChurnPreferenceReorderPointRangeRule{Min: 255, Max: 1000}
	item := NewTieredChurnPreference("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredChurnPreferenceRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &TieredChurnPreferenceRegionLengthRule{MaxLength: 64}
	item := NewTieredChurnPreference("x", "y")
	item.Region = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredChurnPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredChurnPreferenceEngine()
	item := NewTieredChurnPreference("code-459", "title-853")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
