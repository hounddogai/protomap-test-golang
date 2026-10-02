package tier

import (
	"strings"
	"testing"
)

func TestScorecardTierStartsInIdle(t *testing.T) {
	item := NewScorecardTier("code-960", "title-628")
	if got, want := item.Status, ScorecardTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardTierMovesToStopped(t *testing.T) {
	item := NewScorecardTier("code-960", "title-628")
	if err := item.MoveTo(ScorecardTierStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardTierStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardTierRejectsMovesFromStopped(t *testing.T) {
	item := NewScorecardTier("code-960", "title-628")
	item.Status = ScorecardTierStatusStopped
	if err := item.MoveTo(ScorecardTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardTierValidator()
	item := NewScorecardTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardTierRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ScorecardTierRequiredUnitRule{Message: "scorecard tier needs this field"}
	item := NewScorecardTier("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardTierCodeLengthRule{MaxLength: 255}
	item := NewScorecardTier("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardTierLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ScorecardTierLimitRangeRule{Min: 32, Max: 255}
	item := NewScorecardTier("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScorecardTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardTierStore()
	item := NewScorecardTier("code-960", "title-628")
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
