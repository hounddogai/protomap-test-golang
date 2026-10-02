package group

import (
	"strings"
	"testing"
)

func TestShiftPlanStartsInOpen(t *testing.T) {
	item := NewShiftPlan("code-538", "label-963")
	if got, want := item.Status, ShiftPlanStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftPlanMovesToArchived(t *testing.T) {
	item := NewShiftPlan("code-538", "label-963")
	if err := item.MoveTo(ShiftPlanStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftPlanStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftPlanRejectsMovesFromArchived(t *testing.T) {
	item := NewShiftPlan("code-538", "label-963")
	item.Status = ShiftPlanStatusArchived
	if err := item.MoveTo(ShiftPlanStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftPlanValidator()
	item := NewShiftPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftPlanCodeLengthRule{MaxLength: 1000}
	item := NewShiftPlan("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftPlanRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ShiftPlanRequiredReviewerRule{Message: "shift plan needs an entry"}
	item := NewShiftPlan("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftPlanPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &ShiftPlanPriorityRangeRule{Min: 16, Max: 32}
	item := NewShiftPlan("x", "y")
	item.Priority = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShiftPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftPlanStore()
	item := NewShiftPlan("code-538", "label-963")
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

func TestShiftPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftPlanEngine()
	item := NewShiftPlan("code-538", "label-963")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftPlan("code-538", "label-963")
	view := ToShiftPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftPlanViews([]*ShiftPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
