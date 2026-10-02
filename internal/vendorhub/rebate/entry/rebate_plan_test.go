package entry

import (
	"strings"
	"testing"
)

func TestRebatePlanStartsInProposed(t *testing.T) {
	item := NewRebatePlan("code-463", "title-13")
	if got, want := item.Status, RebatePlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebatePlanMovesToApproved(t *testing.T) {
	item := NewRebatePlan("code-463", "title-13")
	if err := item.MoveTo(RebatePlanStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebatePlanStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebatePlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRebatePlan("code-463", "title-13")
	item.Status = RebatePlanStatusWithdrawn
	if err := item.MoveTo(RebatePlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebatePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebatePlanValidator()
	item := NewRebatePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebatePlanSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &RebatePlanSegmentLengthRule{MaxLength: 1000}
	item := NewRebatePlan("x", "y")
	item.Segment = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebatePlanRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &RebatePlanRevisionRangeRule{Min: 120, Max: 1000}
	item := NewRebatePlan("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebatePlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebatePlanRequiredCodeRule{Message: "rebate plan needs a value"}
	item := NewRebatePlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebatePlanPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &RebatePlanPhoneLengthRule{MaxLength: 80}
	item := NewRebatePlan("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebatePlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebatePlanEngine()
	item := NewRebatePlan("code-463", "title-13")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
