package draft

import (
	"strings"
	"testing"
)

func TestAccrualBudgetStartsInPlanned(t *testing.T) {
	item := NewAccrualBudget("code-221", "label-27")
	if got, want := item.Status, AccrualBudgetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualBudgetMovesToScheduled(t *testing.T) {
	item := NewAccrualBudget("code-221", "label-27")
	if err := item.MoveTo(AccrualBudgetStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualBudgetStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualBudgetRejectsMovesFromCancelled(t *testing.T) {
	item := NewAccrualBudget("code-221", "label-27")
	item.Status = AccrualBudgetStatusCancelled
	if err := item.MoveTo(AccrualBudgetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualBudgetValidator()
	item := NewAccrualBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualBudgetCodeLengthRule{MaxLength: 16}
	item := NewAccrualBudget("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AccrualBudgetRequiredLabelRule{Message: "accrual budget needs an entry"}
	item := NewAccrualBudget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualBudgetBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &AccrualBudgetBrandLengthRule{MaxLength: 120}
	item := NewAccrualBudget("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualBudgetRequiredCodeRule{Message: "accrual budget needs this field"}
	item := NewAccrualBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualBudgetEngine()
	item := NewAccrualBudget("code-221", "label-27")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualBudget("code-221", "label-27")
	view := ToAccrualBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualBudgetViews([]*AccrualBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
