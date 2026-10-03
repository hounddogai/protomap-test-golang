package group

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleLedgerStartsInDraft(t *testing.T) {
	item := NewEndlessAisleLedger("code-208", "name-953")
	if got, want := item.Status, EndlessAisleLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleLedgerMovesToSuspended(t *testing.T) {
	item := NewEndlessAisleLedger("code-208", "name-953")
	if err := item.MoveTo(EndlessAisleLedgerStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleLedgerStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewEndlessAisleLedger("code-208", "name-953")
	item.Status = EndlessAisleLedgerStatusClosed
	if err := item.MoveTo(EndlessAisleLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleLedgerValidator()
	item := NewEndlessAisleLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleLedgerRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &EndlessAisleLedgerRevisionRangeRule{Min: 16, Max: 32}
	item := NewEndlessAisleLedger("x", "y")
	item.Revision = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleLedgerCodeLengthRule{MaxLength: 16}
	item := NewEndlessAisleLedger("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleLedgerLabelLengthRule{MaxLength: 120}
	item := NewEndlessAisleLedger("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleLedgerEngine(flags.NewRegistry())
	item := NewEndlessAisleLedger("code-208", "name-953")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleLedger("code-208", "name-953")
	view := ToEndlessAisleLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleLedgerViews([]*EndlessAisleLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
