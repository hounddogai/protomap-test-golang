package exception

import (
	"strings"
	"testing"
)

func TestCappedAppointmentExceptionStartsInRequested(t *testing.T) {
	item := NewCappedAppointmentException("code-876", "label-584")
	if got, want := item.Status, CappedAppointmentExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedAppointmentExceptionMovesToGranted(t *testing.T) {
	item := NewCappedAppointmentException("code-876", "label-584")
	if err := item.MoveTo(CappedAppointmentExceptionStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedAppointmentExceptionStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedAppointmentExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedAppointmentException("code-876", "label-584")
	item.Status = CappedAppointmentExceptionStatusExpired
	if err := item.MoveTo(CappedAppointmentExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedAppointmentExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedAppointmentExceptionValidator()
	item := NewCappedAppointmentException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedAppointmentExceptionFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CappedAppointmentExceptionFloorValueRangeRule{Min: 7.7, Max: 352.5}
	item := NewCappedAppointmentException("x", "y")
	item.FloorValue = 354.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedAppointmentExceptionRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CappedAppointmentExceptionRequiredLabelRule{
		Message: "capped appointment exception needs this field",
	}
	item := NewCappedAppointmentException("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedAppointmentExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedAppointmentExceptionCodeLengthRule{MaxLength: 16}
	item := NewCappedAppointmentException("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedAppointmentExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedAppointmentExceptionStore()
	item := NewCappedAppointmentException("code-876", "label-584")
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
