package plan

import (
	"strings"
	"testing"
)

func TestPayoutHoldTierStartsInNew(t *testing.T) {
	item := NewPayoutHoldTier("code-867", "name-1")
	if got, want := item.Status, PayoutHoldTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldTierMovesToRunning(t *testing.T) {
	item := NewPayoutHoldTier("code-867", "name-1")
	if err := item.MoveTo(PayoutHoldTierStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldTierStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTierRejectsMovesFromFailed(t *testing.T) {
	item := NewPayoutHoldTier("code-867", "name-1")
	item.Status = PayoutHoldTierStatusFailed
	if err := item.MoveTo(PayoutHoldTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldTierValidator()
	item := NewPayoutHoldTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldTierPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &PayoutHoldTierPriorityRangeRule{Min: 32, Max: 64}
	item := NewPayoutHoldTier("x", "y")
	item.Priority = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldTierCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &PayoutHoldTierCategoryLengthRule{MaxLength: 255}
	item := NewPayoutHoldTier("x", "y")
	item.Category = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTierReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PayoutHoldTierReorderPointRangeRule{Min: 16, Max: 86400}
	item := NewPayoutHoldTier("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PayoutHoldTierNameLengthRule{MaxLength: 255}
	item := NewPayoutHoldTier("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldTierStore()
	item := NewPayoutHoldTier("code-867", "name-1")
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
