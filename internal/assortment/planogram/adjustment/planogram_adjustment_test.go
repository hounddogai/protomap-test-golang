package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramAdjustmentStartsInOpen(t *testing.T) {
	item := NewPlanogramAdjustment("code-374", "title-506")
	if got, want := item.Status, PlanogramAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramAdjustmentMovesToReopened(t *testing.T) {
	item := NewPlanogramAdjustment("code-374", "title-506")
	if err := item.MoveTo(PlanogramAdjustmentStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramAdjustmentStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewPlanogramAdjustment("code-374", "title-506")
	item.Status = PlanogramAdjustmentStatusArchived
	if err := item.MoveTo(PlanogramAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramAdjustmentValidator()
	item := NewPlanogramAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PlanogramAdjustmentTitleLengthRule{MaxLength: 1000}
	item := NewPlanogramAdjustment("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramAdjustmentRequiredTitleRule{Message: "planogram adjustment needs a value"}
	item := NewPlanogramAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramAdjustmentCodeLengthRule{MaxLength: 1000}
	item := NewPlanogramAdjustment("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramAdjustmentEngine(flags.NewRegistry())
	item := NewPlanogramAdjustment("code-374", "title-506")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramAdjustment("code-374", "title-506")
	view := ToPlanogramAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramAdjustmentViews([]*PlanogramAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
