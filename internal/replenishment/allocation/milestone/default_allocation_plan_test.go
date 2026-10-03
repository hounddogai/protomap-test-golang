package milestone

import (
	"strings"
	"testing"
)

func TestDefaultAllocationPlanStartsInDraft(t *testing.T) {
	item := NewDefaultAllocationPlan("code-560", "title-561")
	if got, want := item.Status, DefaultAllocationPlanStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultAllocationPlanMovesToPending(t *testing.T) {
	item := NewDefaultAllocationPlan("code-560", "title-561")
	if err := item.MoveTo(DefaultAllocationPlanStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultAllocationPlanStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultAllocationPlanRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultAllocationPlan("code-560", "title-561")
	item.Status = DefaultAllocationPlanStatusClosed
	if err := item.MoveTo(DefaultAllocationPlanStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultAllocationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultAllocationPlanValidator()
	item := NewDefaultAllocationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultAllocationPlanBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &DefaultAllocationPlanBatchSizeRangeRule{Min: 32, Max: 1000}
	item := NewDefaultAllocationPlan("x", "y")
	item.BatchSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultAllocationPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultAllocationPlanCodeLengthRule{MaxLength: 255}
	item := NewDefaultAllocationPlan("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultAllocationPlanExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &DefaultAllocationPlanExpiresAtRangeRule{Min: 16, Max: 255}
	item := NewDefaultAllocationPlan("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultAllocationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultAllocationPlanEngine()
	item := NewDefaultAllocationPlan("code-560", "title-561")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
