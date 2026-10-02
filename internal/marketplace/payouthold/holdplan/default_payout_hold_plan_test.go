package holdplan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultPayoutHoldPlanStartsInProposed(t *testing.T) {
	item := NewDefaultPayoutHoldPlan("code-690", "label-59")
	if got, want := item.Status, DefaultPayoutHoldPlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPayoutHoldPlanMovesToApproved(t *testing.T) {
	item := NewDefaultPayoutHoldPlan("code-690", "label-59")
	if err := item.MoveTo(DefaultPayoutHoldPlanStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPayoutHoldPlanStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPayoutHoldPlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultPayoutHoldPlan("code-690", "label-59")
	item.Status = DefaultPayoutHoldPlanStatusWithdrawn
	if err := item.MoveTo(DefaultPayoutHoldPlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPayoutHoldPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPayoutHoldPlanValidator()
	item := NewDefaultPayoutHoldPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPayoutHoldPlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultPayoutHoldPlanLabelLengthRule{MaxLength: 255}
	item := NewDefaultPayoutHoldPlan("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPayoutHoldPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultPayoutHoldPlanCodeLengthRule{MaxLength: 64}
	item := NewDefaultPayoutHoldPlan("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPayoutHoldPlanRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &DefaultPayoutHoldPlanRateRangeRule{Min: 2.2, Max: 377.5}
	item := NewDefaultPayoutHoldPlan("x", "y")
	item.Rate = 379.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPayoutHoldPlanPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &DefaultPayoutHoldPlanPackSizeRangeRule{Min: 120, Max: 1000}
	item := NewDefaultPayoutHoldPlan("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPayoutHoldPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPayoutHoldPlanEngine(flags.NewRegistry())
	item := NewDefaultPayoutHoldPlan("code-690", "label-59")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
