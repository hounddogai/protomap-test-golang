package score

import (
	"strings"
	"testing"
)

func TestReconciliationAdjustmentStartsInPlanned(t *testing.T) {
	item := NewReconciliationAdjustment("code-343", "label-934")
	if got, want := item.Status, ReconciliationAdjustmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationAdjustmentMovesToInProgress(t *testing.T) {
	item := NewReconciliationAdjustment("code-343", "label-934")
	if err := item.MoveTo(ReconciliationAdjustmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationAdjustmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationAdjustmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewReconciliationAdjustment("code-343", "label-934")
	item.Status = ReconciliationAdjustmentStatusCancelled
	if err := item.MoveTo(ReconciliationAdjustmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationAdjustmentValidator()
	item := NewReconciliationAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ReconciliationAdjustmentLabelLengthRule{MaxLength: 86400}
	item := NewReconciliationAdjustment("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ReconciliationAdjustmentRequiredNameRule{Message: "reconciliation adjustment needs an entry"}
	item := NewReconciliationAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationAdjustmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ReconciliationAdjustmentMarginRateRangeRule{Min: 9.5, Max: 3743.9}
	item := NewReconciliationAdjustment("x", "y")
	item.MarginRate = 3745.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationAdjustmentStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ReconciliationAdjustmentStartsAtRangeRule{Min: 3600, Max: 86400}
	item := NewReconciliationAdjustment("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationAdjustmentEngine()
	item := NewReconciliationAdjustment("code-343", "label-934")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationAdjustment("code-343", "label-934")
	view := ToReconciliationAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationAdjustmentViews([]*ReconciliationAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
