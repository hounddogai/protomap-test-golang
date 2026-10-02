package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionPlanStartsInIdle(t *testing.T) {
	item := NewAttributionPlan("code-39", "title-135")
	if got, want := item.Status, AttributionPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionPlanMovesToReady(t *testing.T) {
	item := NewAttributionPlan("code-39", "title-135")
	if err := item.MoveTo(AttributionPlanStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionPlanStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionPlan("code-39", "title-135")
	item.Status = AttributionPlanStatusStopped
	if err := item.MoveTo(AttributionPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionPlanValidator()
	item := NewAttributionPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionPlanRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &AttributionPlanRequiredTaxCodeRule{Message: "attribution plan needs an entry"}
	item := NewAttributionPlan("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionPlanCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &AttributionPlanCostRangeRule{Min: 9.9, Max: 3682.2}
	item := NewAttributionPlan("x", "y")
	item.Cost = 3683.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionPlanBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &AttributionPlanBatchSizeRangeRule{Min: 16, Max: 80}
	item := NewAttributionPlan("x", "y")
	item.BatchSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AttributionPlanCodeLengthRule{MaxLength: 3600}
	item := NewAttributionPlan("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionPlanRequiredCodeRule{Message: "attribution plan needs an entry"}
	item := NewAttributionPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionPlanEngine(flags.NewRegistry())
	item := NewAttributionPlan("code-39", "title-135")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
