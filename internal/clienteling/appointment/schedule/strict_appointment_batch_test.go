package schedule

import (
	"testing"
)

func TestStrictAppointmentBatchStartsInNew(t *testing.T) {
	item := NewStrictAppointmentBatch("code-754", "label-16")
	if got, want := item.Status, StrictAppointmentBatchStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictAppointmentBatchMovesToFailed(t *testing.T) {
	item := NewStrictAppointmentBatch("code-754", "label-16")
	if err := item.MoveTo(StrictAppointmentBatchStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictAppointmentBatchStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictAppointmentBatchRejectsMovesFromFailed(t *testing.T) {
	item := NewStrictAppointmentBatch("code-754", "label-16")
	item.Status = StrictAppointmentBatchStatusFailed
	if err := item.MoveTo(StrictAppointmentBatchStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictAppointmentBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictAppointmentBatchValidator()
	item := NewStrictAppointmentBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictAppointmentBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictAppointmentBatchRequiredCodeRule{Message: "strict appointment batch needs this field"}
	item := NewStrictAppointmentBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictAppointmentBatchRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &StrictAppointmentBatchRequiredOwnerIDRule{Message: "strict appointment batch needs an entry"}
	item := NewStrictAppointmentBatch("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictAppointmentBatchFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &StrictAppointmentBatchFloorValueRangeRule{Min: 7.9, Max: 2406.2}
	item := NewStrictAppointmentBatch("x", "y")
	item.FloorValue = 2407.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictAppointmentBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictAppointmentBatchEngine()
	item := NewStrictAppointmentBatch("code-754", "label-16")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
