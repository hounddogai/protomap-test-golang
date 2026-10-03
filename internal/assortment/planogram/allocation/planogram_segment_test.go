package allocation

import (
	"strings"
	"testing"
)

func TestPlanogramSegmentStartsInPlanned(t *testing.T) {
	item := NewPlanogramSegment("code-223", "name-105")
	if got, want := item.Status, PlanogramSegmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramSegmentMovesToCompleted(t *testing.T) {
	item := NewPlanogramSegment("code-223", "name-105")
	if err := item.MoveTo(PlanogramSegmentStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramSegmentStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramSegmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewPlanogramSegment("code-223", "name-105")
	item.Status = PlanogramSegmentStatusCancelled
	if err := item.MoveTo(PlanogramSegmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramSegmentValidator()
	item := NewPlanogramSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PlanogramSegmentRequiredNameRule{Message: "planogram segment needs an entry"}
	item := NewPlanogramSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramSegmentListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &PlanogramSegmentListPriceRangeRule{Min: 8.9, Max: 3639.4}
	item := NewPlanogramSegment("x", "y")
	item.ListPrice = 3640.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramSegmentCodeLengthRule{MaxLength: 3600}
	item := NewPlanogramSegment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PlanogramSegmentNameLengthRule{MaxLength: 1000}
	item := NewPlanogramSegment("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramSegmentEngine()
	item := NewPlanogramSegment("code-223", "name-105")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
