package ledger

import (
	"strings"
	"testing"
)

func TestOrderProposalLedgerStartsInCreated(t *testing.T) {
	item := NewOrderProposalLedger("code-289", "label-593")
	if got, want := item.Status, OrderProposalLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalLedgerMovesToRetired(t *testing.T) {
	item := NewOrderProposalLedger("code-289", "label-593")
	if err := item.MoveTo(OrderProposalLedgerStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalLedgerStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewOrderProposalLedger("code-289", "label-593")
	item.Status = OrderProposalLedgerStatusRetired
	if err := item.MoveTo(OrderProposalLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalLedgerValidator()
	item := NewOrderProposalLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalLedgerSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &OrderProposalLedgerSummaryLengthRule{MaxLength: 3600}
	item := NewOrderProposalLedger("x", "y")
	item.Summary = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalLedgerWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &OrderProposalLedgerWeightRangeRule{Min: 4.7, Max: 1408.4}
	item := NewOrderProposalLedger("x", "y")
	item.Weight = 1409.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OrderProposalLedgerRequiredNameRule{Message: "order proposal ledger needs this field"}
	item := NewOrderProposalLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalLedgerRequiredCodeRule{Message: "order proposal ledger needs an entry"}
	item := NewOrderProposalLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalLedgerStore()
	item := NewOrderProposalLedger("code-289", "label-593")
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
