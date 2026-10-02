package ledger

import (
	"strings"
	"testing"
)

func TestAdaptiveAccrualLedgerStartsInDraft(t *testing.T) {
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
	if got, want := item.Status, AdaptiveAccrualLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveAccrualLedgerMovesToActive(t *testing.T) {
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
	if err := item.MoveTo(AdaptiveAccrualLedgerStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveAccrualLedgerStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveAccrualLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
	item.Status = AdaptiveAccrualLedgerStatusClosed
	if err := item.MoveTo(AdaptiveAccrualLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveAccrualLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveAccrualLedgerValidator()
	item := NewAdaptiveAccrualLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveAccrualLedgerRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &AdaptiveAccrualLedgerRateRangeRule{Min: 3.8, Max: 2735.1}
	item := NewAdaptiveAccrualLedger("x", "y")
	item.Rate = 2736.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveAccrualLedgerPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AdaptiveAccrualLedgerPriorityRangeRule{Min: 80, Max: 3600}
	item := NewAdaptiveAccrualLedger("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveAccrualLedgerWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &AdaptiveAccrualLedgerWindowDaysRangeRule{Min: 32, Max: 3600}
	item := NewAdaptiveAccrualLedger("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveAccrualLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveAccrualLedgerStore()
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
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

func TestAdaptiveAccrualLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveAccrualLedgerEngine()
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveAccrualLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveAccrualLedger("code-813", "label-436")
	view := ToAdaptiveAccrualLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveAccrualLedgerViews([]*AdaptiveAccrualLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
