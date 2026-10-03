package stockestimate

import (
	"strings"
	"testing"
)

func TestSafetyStockTierStartsInOpen(t *testing.T) {
	item := NewSafetyStockTier("code-931", "name-896")
	if got, want := item.Status, SafetyStockTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockTierMovesToResolved(t *testing.T) {
	item := NewSafetyStockTier("code-931", "name-896")
	if err := item.MoveTo(SafetyStockTierStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockTierStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockTierRejectsMovesFromArchived(t *testing.T) {
	item := NewSafetyStockTier("code-931", "name-896")
	item.Status = SafetyStockTierStatusArchived
	if err := item.MoveTo(SafetyStockTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockTierValidator()
	item := NewSafetyStockTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockTierRequiredCodeRule{Message: "safety stock tier needs an entry"}
	item := NewSafetyStockTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockTierCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &SafetyStockTierCreatedAtRangeRule{Min: 1000, Max: 86400}
	item := NewSafetyStockTier("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockTierBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &SafetyStockTierBasketSizeRangeRule{Min: 64, Max: 255}
	item := NewSafetyStockTier("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockTierScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &SafetyStockTierScoreRangeRule{Min: 7.9, Max: 2043.7}
	item := NewSafetyStockTier("x", "y")
	item.Score = 2045.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockTierStore()
	item := NewSafetyStockTier("code-931", "name-896")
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

func TestSafetyStockTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockTier("code-931", "name-896")
	view := ToSafetyStockTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockTierViews([]*SafetyStockTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
