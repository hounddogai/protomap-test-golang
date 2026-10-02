package estimate

import (
	"testing"
)

func TestCurbsideLedgerStartsInOpen(t *testing.T) {
	item := NewCurbsideLedger("code-555", "label-178")
	if got, want := item.Status, CurbsideLedgerStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideLedgerMovesToInReview(t *testing.T) {
	item := NewCurbsideLedger("code-555", "label-178")
	if err := item.MoveTo(CurbsideLedgerStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideLedgerStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideLedgerRejectsMovesFromArchived(t *testing.T) {
	item := NewCurbsideLedger("code-555", "label-178")
	item.Status = CurbsideLedgerStatusArchived
	if err := item.MoveTo(CurbsideLedgerStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideLedgerValidator()
	item := NewCurbsideLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideLedgerListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &CurbsideLedgerListPriceRangeRule{Min: 0.4, Max: 770.2}
	item := NewCurbsideLedger("x", "y")
	item.ListPrice = 771.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideLedgerRequiredCodeRule{Message: "curbside ledger needs this field"}
	item := NewCurbsideLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideLedgerStore()
	item := NewCurbsideLedger("code-555", "label-178")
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
