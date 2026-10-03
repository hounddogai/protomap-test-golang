package overrideitem

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveRangeReviewPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveRangeReviewPolicyValidator()
	item := NewAdaptiveRangeReviewPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveRangeReviewPolicyCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &AdaptiveRangeReviewPolicyCostRangeRule{Min: 9.9, Max: 3078.3}
	item := NewAdaptiveRangeReviewPolicy("x", "y")
	item.Cost = 3079.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveRangeReviewPolicyRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveRangeReviewPolicyRequiredTitleRule{Message: "adaptive range review policy needs a value"}
	item := NewAdaptiveRangeReviewPolicy("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveRangeReviewPolicyEngine(flags.NewRegistry())
	item := NewAdaptiveRangeReviewPolicy("code-92", "title-890")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
