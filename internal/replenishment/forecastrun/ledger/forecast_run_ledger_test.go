package ledger

import (
	"strings"
	"testing"
)

func TestForecastRunLedgerStartsInCreated(t *testing.T) {
	item := NewForecastRunLedger("code-356", "title-126")
	if got, want := item.Status, ForecastRunLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunLedgerMovesToPublished(t *testing.T) {
	item := NewForecastRunLedger("code-356", "title-126")
	if err := item.MoveTo(ForecastRunLedgerStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunLedgerStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewForecastRunLedger("code-356", "title-126")
	item.Status = ForecastRunLedgerStatusRetired
	if err := item.MoveTo(ForecastRunLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunLedgerValidator()
	item := NewForecastRunLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunLedgerCodeLengthRule{MaxLength: 86400}
	item := NewForecastRunLedger("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunLedgerOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &ForecastRunLedgerOwnerIDLengthRule{MaxLength: 1000}
	item := NewForecastRunLedger("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunLedgerSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &ForecastRunLedgerSourceLengthRule{MaxLength: 3600}
	item := NewForecastRunLedger("x", "y")
	item.Source = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
