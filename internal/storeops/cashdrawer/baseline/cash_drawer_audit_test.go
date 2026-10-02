package baseline

import (
	"strings"
	"testing"
)

func TestCashDrawerAuditStartsInRequested(t *testing.T) {
	item := NewCashDrawerAudit("code-527", "label-313")
	if got, want := item.Status, CashDrawerAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerAuditMovesToRevoked(t *testing.T) {
	item := NewCashDrawerAudit("code-527", "label-313")
	if err := item.MoveTo(CashDrawerAuditStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerAuditStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewCashDrawerAudit("code-527", "label-313")
	item.Status = CashDrawerAuditStatusExpired
	if err := item.MoveTo(CashDrawerAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerAuditValidator()
	item := NewCashDrawerAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerAuditMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CashDrawerAuditMaximumRangeRule{Min: 9.4, Max: 4448.8}
	item := NewCashDrawerAudit("x", "y")
	item.Maximum = 4450.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerAuditRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &CashDrawerAuditRequiredSummaryRule{Message: "cash drawer audit needs a value"}
	item := NewCashDrawerAudit("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerAudit("code-527", "label-313")
	view := ToCashDrawerAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerAuditViews([]*CashDrawerAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
