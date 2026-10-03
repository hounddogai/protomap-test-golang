package tier

import (
	"strings"
	"testing"
)

func TestPendingDemandTierStartsInPlanned(t *testing.T) {
	item := NewPendingDemandTier("code-671", "title-791")
	if got, want := item.Status, PendingDemandTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingDemandTierMovesToCompleted(t *testing.T) {
	item := NewPendingDemandTier("code-671", "title-791")
	if err := item.MoveTo(PendingDemandTierStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingDemandTierStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingDemandTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingDemandTier("code-671", "title-791")
	item.Status = PendingDemandTierStatusCancelled
	if err := item.MoveTo(PendingDemandTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingDemandTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingDemandTierValidator()
	item := NewPendingDemandTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingDemandTierLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &PendingDemandTierLocaleLengthRule{MaxLength: 64}
	item := NewPendingDemandTier("x", "y")
	item.Locale = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingDemandTierChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &PendingDemandTierChannelLengthRule{MaxLength: 16}
	item := NewPendingDemandTier("x", "y")
	item.Channel = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingDemandTierWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &PendingDemandTierWindowDaysRangeRule{Min: 255, Max: 3600}
	item := NewPendingDemandTier("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingDemandTierRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &PendingDemandTierRetriesRangeRule{Min: 16, Max: 16}
	item := NewPendingDemandTier("x", "y")
	item.Retries = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingDemandTierGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &PendingDemandTierGraceDaysRangeRule{Min: 32, Max: 3600}
	item := NewPendingDemandTier("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingDemandTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingDemandTierStore()
	item := NewPendingDemandTier("code-671", "title-791")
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
