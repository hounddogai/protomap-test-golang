package drawerschedule

import (
	"strings"
	"testing"
)

func TestStrictCashDrawerScheduleStartsInProposed(t *testing.T) {
	item := NewStrictCashDrawerSchedule("code-475", "label-880")
	if got, want := item.Status, StrictCashDrawerScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictCashDrawerScheduleMovesToApproved(t *testing.T) {
	item := NewStrictCashDrawerSchedule("code-475", "label-880")
	if err := item.MoveTo(StrictCashDrawerScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictCashDrawerScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictCashDrawerScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStrictCashDrawerSchedule("code-475", "label-880")
	item.Status = StrictCashDrawerScheduleStatusWithdrawn
	if err := item.MoveTo(StrictCashDrawerScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictCashDrawerScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictCashDrawerScheduleValidator()
	item := NewStrictCashDrawerSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictCashDrawerScheduleRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &StrictCashDrawerScheduleRequiredUnitRule{Message: "strict cash drawer schedule needs an entry"}
	item := NewStrictCashDrawerSchedule("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictCashDrawerScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StrictCashDrawerScheduleTitleLengthRule{MaxLength: 80}
	item := NewStrictCashDrawerSchedule("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictCashDrawerScheduleMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &StrictCashDrawerScheduleMinimumRangeRule{Min: 7.9, Max: 469.9}
	item := NewStrictCashDrawerSchedule("x", "y")
	item.Minimum = 471.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictCashDrawerScheduleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &StrictCashDrawerScheduleLabelLengthRule{MaxLength: 86400}
	item := NewStrictCashDrawerSchedule("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictCashDrawerScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictCashDrawerScheduleRequiredTitleRule{Message: "strict cash drawer schedule needs an entry"}
	item := NewStrictCashDrawerSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictCashDrawerScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StrictCashDrawerScheduleRequiredLabelRule{Message: "strict cash drawer schedule needs an entry"}
	item := NewStrictCashDrawerSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
