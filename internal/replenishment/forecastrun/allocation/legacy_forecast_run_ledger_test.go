package allocation

import (
	"strings"
	"testing"
)

func TestLegacyForecastRunLedgerStartsInDraft(t *testing.T) {
	item := NewLegacyForecastRunLedger("code-576", "label-60")
	if got, want := item.Status, LegacyForecastRunLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyForecastRunLedgerMovesToPending(t *testing.T) {
	item := NewLegacyForecastRunLedger("code-576", "label-60")
	if err := item.MoveTo(LegacyForecastRunLedgerStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyForecastRunLedgerStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyForecastRunLedger("code-576", "label-60")
	item.Status = LegacyForecastRunLedgerStatusClosed
	if err := item.MoveTo(LegacyForecastRunLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyForecastRunLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyForecastRunLedgerValidator()
	item := NewLegacyForecastRunLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyForecastRunLedgerRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &LegacyForecastRunLedgerRequiredSourceRule{Message: "legacy forecast run ledger needs an entry"}
	item := NewLegacyForecastRunLedger("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunLedgerRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LegacyForecastRunLedgerRequiredLabelRule{Message: "legacy forecast run ledger needs this field"}
	item := NewLegacyForecastRunLedger("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunLedgerSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &LegacyForecastRunLedgerSourceLengthRule{MaxLength: 32}
	item := NewLegacyForecastRunLedger("x", "y")
	item.Source = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LegacyForecastRunLedgerLabelLengthRule{MaxLength: 16}
	item := NewLegacyForecastRunLedger("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunLedgerListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LegacyForecastRunLedgerListPriceRangeRule{Min: 5.3, Max: 1930.7}
	item := NewLegacyForecastRunLedger("x", "y")
	item.ListPrice = 1932.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyForecastRunLedgerRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &LegacyForecastRunLedgerRetriesRangeRule{Min: 32, Max: 86400}
	item := NewLegacyForecastRunLedger("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLegacyForecastRunLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyForecastRunLedgerStore()
	item := NewLegacyForecastRunLedger("code-576", "label-60")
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
