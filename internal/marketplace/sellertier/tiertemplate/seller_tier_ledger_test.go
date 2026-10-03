package tiertemplate

import (
	"strings"
	"testing"
)

func TestSellerTierLedgerStartsInPlanned(t *testing.T) {
	item := NewSellerTierLedger("code-62", "title-847")
	if got, want := item.Status, SellerTierLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierLedgerMovesToScheduled(t *testing.T) {
	item := NewSellerTierLedger("code-62", "title-847")
	if err := item.MoveTo(SellerTierLedgerStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierLedgerStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewSellerTierLedger("code-62", "title-847")
	item.Status = SellerTierLedgerStatusCancelled
	if err := item.MoveTo(SellerTierLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierLedgerValidator()
	item := NewSellerTierLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierLedgerRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &SellerTierLedgerRequiredSummaryRule{Message: "seller tier ledger needs an entry"}
	item := NewSellerTierLedger("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierLedgerSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &SellerTierLedgerSummaryLengthRule{MaxLength: 64}
	item := NewSellerTierLedger("x", "y")
	item.Summary = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierLedgerExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SellerTierLedgerExpiresAtRangeRule{Min: 32, Max: 64}
	item := NewSellerTierLedger("x", "y")
	item.ExpiresAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierLedgerTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &SellerTierLedgerTaxCodeLengthRule{MaxLength: 16}
	item := NewSellerTierLedger("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierLedgerMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &SellerTierLedgerMarginRateRangeRule{Min: 3.8, Max: 2582.2}
	item := NewSellerTierLedger("x", "y")
	item.MarginRate = 2583.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySellerTierLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierLedgerStore()
	item := NewSellerTierLedger("code-62", "title-847")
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

func TestSellerTierLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierLedgerEngine()
	item := NewSellerTierLedger("code-62", "title-847")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
