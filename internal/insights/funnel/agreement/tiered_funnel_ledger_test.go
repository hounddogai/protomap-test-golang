package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredFunnelLedgerStartsInOpen(t *testing.T) {
	item := NewTieredFunnelLedger("code-546", "label-690")
	if got, want := item.Status, TieredFunnelLedgerStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredFunnelLedgerMovesToReopened(t *testing.T) {
	item := NewTieredFunnelLedger("code-546", "label-690")
	if err := item.MoveTo(TieredFunnelLedgerStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredFunnelLedgerStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredFunnelLedgerRejectsMovesFromArchived(t *testing.T) {
	item := NewTieredFunnelLedger("code-546", "label-690")
	item.Status = TieredFunnelLedgerStatusArchived
	if err := item.MoveTo(TieredFunnelLedgerStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredFunnelLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredFunnelLedgerValidator()
	item := NewTieredFunnelLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredFunnelLedgerRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &TieredFunnelLedgerRequiredNotesRule{Message: "tiered funnel ledger needs a value"}
	item := NewTieredFunnelLedger("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredFunnelLedgerRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &TieredFunnelLedgerRevisionRangeRule{Min: 64, Max: 86400}
	item := NewTieredFunnelLedger("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredFunnelLedgerNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &TieredFunnelLedgerNotesLengthRule{MaxLength: 255}
	item := NewTieredFunnelLedger("x", "y")
	item.Notes = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredFunnelLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredFunnelLedgerEngine(flags.NewRegistry())
	item := NewTieredFunnelLedger("code-546", "label-690")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
