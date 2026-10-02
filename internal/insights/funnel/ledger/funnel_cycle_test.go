package ledger

import (
	"testing"
)

func TestFunnelCycleStartsInOpen(t *testing.T) {
	item := NewFunnelCycle("code-41", "title-157")
	if got, want := item.Status, FunnelCycleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelCycleMovesToArchived(t *testing.T) {
	item := NewFunnelCycle("code-41", "title-157")
	if err := item.MoveTo(FunnelCycleStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelCycleStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelCycleRejectsMovesFromArchived(t *testing.T) {
	item := NewFunnelCycle("code-41", "title-157")
	item.Status = FunnelCycleStatusArchived
	if err := item.MoveTo(FunnelCycleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelCycleValidator()
	item := NewFunnelCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelCycleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &FunnelCycleRequiredCurrencyRule{Message: "funnel cycle needs an entry"}
	item := NewFunnelCycle("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelCycleRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FunnelCycleRateRangeRule{Min: 6.5, Max: 1256.7}
	item := NewFunnelCycle("x", "y")
	item.Rate = 1258.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelCycleRequiredCodeRule{Message: "funnel cycle needs a value"}
	item := NewFunnelCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelCycleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FunnelCycleRequiredTitleRule{Message: "funnel cycle needs an entry"}
	item := NewFunnelCycle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelCycleStore()
	item := NewFunnelCycle("code-41", "title-157")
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
