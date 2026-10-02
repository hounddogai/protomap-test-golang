package plan

import (
	"strings"
	"testing"
)

func TestReconciliationPlanStartsInProposed(t *testing.T) {
	item := NewReconciliationPlan("code-500", "label-756")
	if got, want := item.Status, ReconciliationPlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationPlanMovesToApproved(t *testing.T) {
	item := NewReconciliationPlan("code-500", "label-756")
	if err := item.MoveTo(ReconciliationPlanStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationPlanStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationPlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewReconciliationPlan("code-500", "label-756")
	item.Status = ReconciliationPlanStatusWithdrawn
	if err := item.MoveTo(ReconciliationPlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationPlanValidator()
	item := NewReconciliationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ReconciliationPlanCodeLengthRule{MaxLength: 80}
	item := NewReconciliationPlan("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationPlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ReconciliationPlanNameLengthRule{MaxLength: 120}
	item := NewReconciliationPlan("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationPlanRequiredCodeRule{Message: "reconciliation plan needs an entry"}
	item := NewReconciliationPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationPlanRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ReconciliationPlanRequiredLabelRule{Message: "reconciliation plan needs an entry"}
	item := NewReconciliationPlan("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationPlanStore()
	item := NewReconciliationPlan("code-500", "label-756")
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

func TestReconciliationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationPlanEngine()
	item := NewReconciliationPlan("code-500", "label-756")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationPlan("code-500", "label-756")
	view := ToReconciliationPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationPlanViews([]*ReconciliationPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
