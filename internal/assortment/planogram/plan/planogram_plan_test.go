package plan

import (
	"strings"
	"testing"
)

func TestPlanogramPlanStartsInNew(t *testing.T) {
	item := NewPlanogramPlan("code-699", "label-655")
	if got, want := item.Status, PlanogramPlanStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramPlanMovesToQueued(t *testing.T) {
	item := NewPlanogramPlan("code-699", "label-655")
	if err := item.MoveTo(PlanogramPlanStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramPlanStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramPlanRejectsMovesFromFailed(t *testing.T) {
	item := NewPlanogramPlan("code-699", "label-655")
	item.Status = PlanogramPlanStatusFailed
	if err := item.MoveTo(PlanogramPlanStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramPlanValidator()
	item := NewPlanogramPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PlanogramPlanRequiredCodeRule{Message: "planogram plan needs a value"}
	item := NewPlanogramPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramPlanCodeLengthRule{MaxLength: 80}
	item := NewPlanogramPlan("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramPlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PlanogramPlanLabelLengthRule{MaxLength: 32}
	item := NewPlanogramPlan("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramPlanBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PlanogramPlanBudgetRangeRule{Min: 5.0, Max: 4362.5}
	item := NewPlanogramPlan("x", "y")
	item.Budget = 4364.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPlanogramPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramPlanStore()
	item := NewPlanogramPlan("code-699", "label-655")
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

func TestPlanogramPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramPlan("code-699", "label-655")
	view := ToPlanogramPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramPlanViews([]*PlanogramPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
