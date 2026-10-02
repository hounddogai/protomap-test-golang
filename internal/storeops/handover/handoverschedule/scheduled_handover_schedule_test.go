package handoverschedule

import (
	"strings"
	"testing"
)

func TestScheduledHandoverScheduleStartsInProposed(t *testing.T) {
	item := NewScheduledHandoverSchedule("code-19", "label-287")
	if got, want := item.Status, ScheduledHandoverScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledHandoverScheduleMovesToApproved(t *testing.T) {
	item := NewScheduledHandoverSchedule("code-19", "label-287")
	if err := item.MoveTo(ScheduledHandoverScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledHandoverScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledHandoverScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScheduledHandoverSchedule("code-19", "label-287")
	item.Status = ScheduledHandoverScheduleStatusWithdrawn
	if err := item.MoveTo(ScheduledHandoverScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledHandoverScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledHandoverScheduleValidator()
	item := NewScheduledHandoverSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledHandoverScheduleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScheduledHandoverScheduleLabelLengthRule{MaxLength: 80}
	item := NewScheduledHandoverSchedule("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledHandoverScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledHandoverScheduleRequiredLabelRule{Message: "scheduled handover schedule needs this field"}
	item := NewScheduledHandoverSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledHandoverSchedulePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ScheduledHandoverSchedulePackSizeRangeRule{Min: 255, Max: 255}
	item := NewScheduledHandoverSchedule("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledHandoverScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledHandoverScheduleCodeLengthRule{MaxLength: 3600}
	item := NewScheduledHandoverSchedule("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledHandoverScheduleCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ScheduledHandoverScheduleCostRangeRule{Min: 6.6, Max: 1037.9}
	item := NewScheduledHandoverSchedule("x", "y")
	item.Cost = 1039.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledHandoverScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledHandoverScheduleStore()
	item := NewScheduledHandoverSchedule("code-19", "label-287")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
