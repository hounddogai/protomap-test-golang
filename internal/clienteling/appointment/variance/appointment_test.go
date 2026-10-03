package variance

import (
	"testing"
)

func TestAppointmentPolicyStartsInRequested(t *testing.T) {
	item := NewAppointmentPolicy("code-431", "name-139")
	if got, want := item.Status, AppointmentPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentPolicyMovesToExpired(t *testing.T) {
	item := NewAppointmentPolicy("code-431", "name-139")
	if err := item.MoveTo(AppointmentPolicyStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentPolicyStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentPolicy("code-431", "name-139")
	item.Status = AppointmentPolicyStatusExpired
	if err := item.MoveTo(AppointmentPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
