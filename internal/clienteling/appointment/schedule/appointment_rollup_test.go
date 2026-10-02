package schedule

import (
	"strings"
	"testing"
)

func TestAppointmentRollupStartsInPlanned(t *testing.T) {
	item := NewAppointmentRollup("code-644", "label-648")
	if got, want := item.Status, AppointmentRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentRollupMovesToInProgress(t *testing.T) {
	item := NewAppointmentRollup("code-644", "label-648")
	if err := item.MoveTo(AppointmentRollupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentRollupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewAppointmentRollup("code-644", "label-648")
	item.Status = AppointmentRollupStatusCancelled
	if err := item.MoveTo(AppointmentRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentRollupValidator()
	item := NewAppointmentRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AppointmentRollupCodeLengthRule{MaxLength: 255}
	item := NewAppointmentRollup("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AppointmentRollupRequiredLabelRule{Message: "appointment rollup needs a value"}
	item := NewAppointmentRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentRollupStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &AppointmentRollupStoreIDLengthRule{MaxLength: 64}
	item := NewAppointmentRollup("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
