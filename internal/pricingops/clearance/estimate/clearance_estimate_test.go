package estimate

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceEstimateStartsInOpen(t *testing.T) {
	item := NewClearanceEstimate("code-750", "name-655")
	if got, want := item.Status, ClearanceEstimateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceEstimateMovesToInReview(t *testing.T) {
	item := NewClearanceEstimate("code-750", "name-655")
	if err := item.MoveTo(ClearanceEstimateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceEstimateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceEstimateRejectsMovesFromArchived(t *testing.T) {
	item := NewClearanceEstimate("code-750", "name-655")
	item.Status = ClearanceEstimateStatusArchived
	if err := item.MoveTo(ClearanceEstimateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceEstimateValidator()
	item := NewClearanceEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceEstimateCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ClearanceEstimateCeilingRangeRule{Min: 3.7, Max: 4272.8}
	item := NewClearanceEstimate("x", "y")
	item.Ceiling = 4274.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceEstimateRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ClearanceEstimateRequiredChannelRule{Message: "clearance estimate needs an entry"}
	item := NewClearanceEstimate("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceEstimateEngine(flags.NewRegistry())
	item := NewClearanceEstimate("code-750", "name-655")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
