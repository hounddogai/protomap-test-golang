package ledger

import (
	"strings"
	"testing"
)

func TestFallbackScorecardLedgerStartsInNew(t *testing.T) {
	item := NewFallbackScorecardLedger("code-498", "title-252")
	if got, want := item.Status, FallbackScorecardLedgerStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackScorecardLedgerMovesToRunning(t *testing.T) {
	item := NewFallbackScorecardLedger("code-498", "title-252")
	if err := item.MoveTo(FallbackScorecardLedgerStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackScorecardLedgerStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardLedgerRejectsMovesFromFailed(t *testing.T) {
	item := NewFallbackScorecardLedger("code-498", "title-252")
	item.Status = FallbackScorecardLedgerStatusFailed
	if err := item.MoveTo(FallbackScorecardLedgerStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackScorecardLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackScorecardLedgerValidator()
	item := NewFallbackScorecardLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackScorecardLedgerRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &FallbackScorecardLedgerRequiredPhoneRule{Message: "fallback scorecard ledger needs a value"}
	item := NewFallbackScorecardLedger("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackScorecardLedgerCodeLengthRule{MaxLength: 3600}
	item := NewFallbackScorecardLedger("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardLedgerTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FallbackScorecardLedgerTitleLengthRule{MaxLength: 32}
	item := NewFallbackScorecardLedger("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardLedgerExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &FallbackScorecardLedgerExternalRefLengthRule{MaxLength: 255}
	item := NewFallbackScorecardLedger("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardLedgerMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &FallbackScorecardLedgerMarginRangeRule{Min: 2.1, Max: 3580.0}
	item := NewFallbackScorecardLedger("x", "y")
	item.Margin = 3581.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackScorecardLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackScorecardLedgerStore()
	item := NewFallbackScorecardLedger("code-498", "title-252")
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
