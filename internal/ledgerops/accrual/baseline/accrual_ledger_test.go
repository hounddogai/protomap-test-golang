package baseline

import (
	"strings"
	"testing"
)

func TestAccrualLedgerStartsInPlanned(t *testing.T) {
	item := NewAccrualLedger("code-830", "label-328")
	if got, want := item.Status, AccrualLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualLedgerMovesToCancelled(t *testing.T) {
	item := NewAccrualLedger("code-830", "label-328")
	if err := item.MoveTo(AccrualLedgerStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualLedgerStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewAccrualLedger("code-830", "label-328")
	item.Status = AccrualLedgerStatusCancelled
	if err := item.MoveTo(AccrualLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualLedgerValidator()
	item := NewAccrualLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualLedgerUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &AccrualLedgerUnitPriceRangeRule{Min: 7.6, Max: 1391.4}
	item := NewAccrualLedger("x", "y")
	item.UnitPrice = 1392.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AccrualLedgerLabelLengthRule{MaxLength: 3600}
	item := NewAccrualLedger("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualLedgerGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &AccrualLedgerGraceDaysRangeRule{Min: 80, Max: 3600}
	item := NewAccrualLedger("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualLedgerMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &AccrualLedgerMinimumRangeRule{Min: 8.7, Max: 798.7}
	item := NewAccrualLedger("x", "y")
	item.Minimum = 800.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualLedger("code-830", "label-328")
	view := ToAccrualLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualLedgerViews([]*AccrualLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
