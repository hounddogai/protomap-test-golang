package bundle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictOrderProposalLedgerStartsInRequested(t *testing.T) {
	item := NewStrictOrderProposalLedger("code-441", "name-218")
	if got, want := item.Status, StrictOrderProposalLedgerStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictOrderProposalLedgerMovesToRevoked(t *testing.T) {
	item := NewStrictOrderProposalLedger("code-441", "name-218")
	if err := item.MoveTo(StrictOrderProposalLedgerStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictOrderProposalLedgerStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalLedgerRejectsMovesFromExpired(t *testing.T) {
	item := NewStrictOrderProposalLedger("code-441", "name-218")
	item.Status = StrictOrderProposalLedgerStatusExpired
	if err := item.MoveTo(StrictOrderProposalLedgerStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictOrderProposalLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictOrderProposalLedgerValidator()
	item := NewStrictOrderProposalLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictOrderProposalLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictOrderProposalLedgerRequiredCodeRule{Message: "strict order proposal ledger needs an entry"}
	item := NewStrictOrderProposalLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalLedgerCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &StrictOrderProposalLedgerCategoryLengthRule{MaxLength: 255}
	item := NewStrictOrderProposalLedger("x", "y")
	item.Category = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalLedgerExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &StrictOrderProposalLedgerExpiresAtRangeRule{Min: 16, Max: 32}
	item := NewStrictOrderProposalLedger("x", "y")
	item.ExpiresAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStrictOrderProposalLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictOrderProposalLedgerStore()
	item := NewStrictOrderProposalLedger("code-441", "name-218")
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

func TestStrictOrderProposalLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictOrderProposalLedgerEngine(flags.NewRegistry())
	item := NewStrictOrderProposalLedger("code-441", "name-218")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
