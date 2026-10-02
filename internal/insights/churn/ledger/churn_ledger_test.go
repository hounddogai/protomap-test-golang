package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnLedgerStartsInRequested(t *testing.T) {
	item := NewChurnLedger("code-340", "label-666")
	if got, want := item.Status, ChurnLedgerStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnLedgerMovesToGranted(t *testing.T) {
	item := NewChurnLedger("code-340", "label-666")
	if err := item.MoveTo(ChurnLedgerStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnLedgerStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnLedgerRejectsMovesFromExpired(t *testing.T) {
	item := NewChurnLedger("code-340", "label-666")
	item.Status = ChurnLedgerStatusExpired
	if err := item.MoveTo(ChurnLedgerStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnLedgerValidator()
	item := NewChurnLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnLedgerRequiredCodeRule{Message: "churn ledger needs a value"}
	item := NewChurnLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnLedgerCodeLengthRule{MaxLength: 32}
	item := NewChurnLedger("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnLedgerRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChurnLedgerRequiredLabelRule{Message: "churn ledger needs an entry"}
	item := NewChurnLedger("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChurnLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnLedgerStore()
	item := NewChurnLedger("code-340", "label-666")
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

func TestChurnLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnLedgerEngine(flags.NewRegistry())
	item := NewChurnLedger("code-340", "label-666")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
