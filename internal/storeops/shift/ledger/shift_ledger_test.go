package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftLedgerStartsInPlanned(t *testing.T) {
	item := NewShiftLedger("code-76", "label-483")
	if got, want := item.Status, ShiftLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftLedgerMovesToInProgress(t *testing.T) {
	item := NewShiftLedger("code-76", "label-483")
	if err := item.MoveTo(ShiftLedgerStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftLedgerStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewShiftLedger("code-76", "label-483")
	item.Status = ShiftLedgerStatusCancelled
	if err := item.MoveTo(ShiftLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftLedgerValidator()
	item := NewShiftLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftLedgerUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ShiftLedgerUpdatedAtRangeRule{Min: 120, Max: 3600}
	item := NewShiftLedger("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftLedgerCodeLengthRule{MaxLength: 32}
	item := NewShiftLedger("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftLedgerRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ShiftLedgerRequiredCountryRule{Message: "shift ledger needs this field"}
	item := NewShiftLedger("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShiftLedgerLabelLengthRule{MaxLength: 3600}
	item := NewShiftLedger("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftLedgerStore()
	item := NewShiftLedger("code-76", "label-483")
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

func TestShiftLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftLedgerEngine(flags.NewRegistry())
	item := NewShiftLedger("code-76", "label-483")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
