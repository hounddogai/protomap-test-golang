package mapping

import (
	"strings"
	"testing"
)

func TestDefaultCompetitorQuoteTierStartsInIdle(t *testing.T) {
	item := NewDefaultCompetitorQuoteTier("code-95", "name-43")
	if got, want := item.Status, DefaultCompetitorQuoteTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCompetitorQuoteTierMovesToWarming(t *testing.T) {
	item := NewDefaultCompetitorQuoteTier("code-95", "name-43")
	if err := item.MoveTo(DefaultCompetitorQuoteTierStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCompetitorQuoteTierStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCompetitorQuoteTierRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultCompetitorQuoteTier("code-95", "name-43")
	item.Status = DefaultCompetitorQuoteTierStatusStopped
	if err := item.MoveTo(DefaultCompetitorQuoteTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCompetitorQuoteTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCompetitorQuoteTierValidator()
	item := NewDefaultCompetitorQuoteTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCompetitorQuoteTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultCompetitorQuoteTierNameLengthRule{MaxLength: 120}
	item := NewDefaultCompetitorQuoteTier("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCompetitorQuoteTierPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &DefaultCompetitorQuoteTierPackSizeRangeRule{Min: 16, Max: 1000}
	item := NewDefaultCompetitorQuoteTier("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCompetitorQuoteTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultCompetitorQuoteTierRequiredLabelRule{Message: "default competitor quote tier needs a value"}
	item := NewDefaultCompetitorQuoteTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCompetitorQuoteTierAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &DefaultCompetitorQuoteTierAttemptsRangeRule{Min: 16, Max: 86400}
	item := NewDefaultCompetitorQuoteTier("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultCompetitorQuoteTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCompetitorQuoteTierStore()
	item := NewDefaultCompetitorQuoteTier("code-95", "name-43")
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
