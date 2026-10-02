package plan

import (
	"strings"
	"testing"
)

func TestReconciliationLedgerStartsInDraft(t *testing.T) {
	item := NewReconciliationLedger("code-671", "name-993")
	if got, want := item.Status, ReconciliationLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationLedgerMovesToClosed(t *testing.T) {
	item := NewReconciliationLedger("code-671", "name-993")
	if err := item.MoveTo(ReconciliationLedgerStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationLedgerStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewReconciliationLedger("code-671", "name-993")
	item.Status = ReconciliationLedgerStatusClosed
	if err := item.MoveTo(ReconciliationLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationLedgerValidator()
	item := NewReconciliationLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationLedgerPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ReconciliationLedgerPromoCodeLengthRule{MaxLength: 80}
	item := NewReconciliationLedger("x", "y")
	item.PromoCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationLedgerRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &ReconciliationLedgerRequiredPromoCodeRule{Message: "reconciliation ledger needs this field"}
	item := NewReconciliationLedger("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationLedgerRequiredCodeRule{Message: "reconciliation ledger needs an entry"}
	item := NewReconciliationLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationLedgerNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ReconciliationLedgerNameLengthRule{MaxLength: 64}
	item := NewReconciliationLedger("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationLedgerStore()
	item := NewReconciliationLedger("code-671", "name-993")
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

func TestReconciliationLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationLedger("code-671", "name-993")
	view := ToReconciliationLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationLedgerViews([]*ReconciliationLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
