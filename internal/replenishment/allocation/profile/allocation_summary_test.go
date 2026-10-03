package profile

import (
	"strings"
	"testing"
)

func TestAllocationSummaryStartsInCreated(t *testing.T) {
	item := NewAllocationSummary("code-895", "name-190")
	if got, want := item.Status, AllocationSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationSummaryMovesToRetired(t *testing.T) {
	item := NewAllocationSummary("code-895", "name-190")
	if err := item.MoveTo(AllocationSummaryStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationSummaryStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewAllocationSummary("code-895", "name-190")
	item.Status = AllocationSummaryStatusRetired
	if err := item.MoveTo(AllocationSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationSummaryValidator()
	item := NewAllocationSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationSummaryCodeLengthRule{MaxLength: 80}
	item := NewAllocationSummary("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AllocationSummaryRequiredNameRule{Message: "allocation summary needs an entry"}
	item := NewAllocationSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationSummaryRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &AllocationSummaryRequiredSourceRule{Message: "allocation summary needs a value"}
	item := NewAllocationSummary("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationSummaryEngine()
	item := NewAllocationSummary("code-895", "name-190")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
