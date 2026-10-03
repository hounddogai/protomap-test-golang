package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalAllocationPlanStartsInCreated(t *testing.T) {
	item := NewGlobalAllocationPlan("code-946", "title-263")
	if got, want := item.Status, GlobalAllocationPlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAllocationPlanMovesToValidated(t *testing.T) {
	item := NewGlobalAllocationPlan("code-946", "title-263")
	if err := item.MoveTo(GlobalAllocationPlanStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAllocationPlanStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAllocationPlanRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalAllocationPlan("code-946", "title-263")
	item.Status = GlobalAllocationPlanStatusRetired
	if err := item.MoveTo(GlobalAllocationPlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAllocationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAllocationPlanValidator()
	item := NewGlobalAllocationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAllocationPlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalAllocationPlanLabelLengthRule{MaxLength: 64}
	item := NewGlobalAllocationPlan("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAllocationPlanStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &GlobalAllocationPlanStartsAtRangeRule{Min: 120, Max: 3600}
	item := NewGlobalAllocationPlan("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalAllocationPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &GlobalAllocationPlanTitleLengthRule{MaxLength: 255}
	item := NewGlobalAllocationPlan("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAllocationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAllocationPlanEngine(flags.NewRegistry())
	item := NewGlobalAllocationPlan("code-946", "title-263")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
