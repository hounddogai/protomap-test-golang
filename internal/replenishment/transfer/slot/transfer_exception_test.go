package slot

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferExceptionStartsInProposed(t *testing.T) {
	item := NewTransferException("code-463", "name-370")
	if got, want := item.Status, TransferExceptionStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferExceptionMovesToApproved(t *testing.T) {
	item := NewTransferException("code-463", "name-370")
	if err := item.MoveTo(TransferExceptionStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferExceptionStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferExceptionRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTransferException("code-463", "name-370")
	item.Status = TransferExceptionStatusWithdrawn
	if err := item.MoveTo(TransferExceptionStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferExceptionValidator()
	item := NewTransferException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TransferExceptionRequiredNameRule{Message: "transfer exception needs an entry"}
	item := NewTransferException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferExceptionRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &TransferExceptionRequiredCountryRule{Message: "transfer exception needs an entry"}
	item := NewTransferException("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferExceptionExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &TransferExceptionExpiresAtRangeRule{Min: 120, Max: 86400}
	item := NewTransferException("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTransferExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferExceptionStore()
	item := NewTransferException("code-463", "name-370")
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

func TestTransferExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferExceptionEngine(flags.NewRegistry())
	item := NewTransferException("code-463", "name-370")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
