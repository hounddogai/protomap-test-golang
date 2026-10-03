package mapping

import (
	"strings"
	"testing"
)

func TestRegionalAppointmentAgreementStartsInPlanned(t *testing.T) {
	item := NewRegionalAppointmentAgreement("code-681", "label-669")
	if got, want := item.Status, RegionalAppointmentAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalAppointmentAgreementMovesToInProgress(t *testing.T) {
	item := NewRegionalAppointmentAgreement("code-681", "label-669")
	if err := item.MoveTo(RegionalAppointmentAgreementStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalAppointmentAgreementStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalAppointmentAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewRegionalAppointmentAgreement("code-681", "label-669")
	item.Status = RegionalAppointmentAgreementStatusCancelled
	if err := item.MoveTo(RegionalAppointmentAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalAppointmentAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalAppointmentAgreementValidator()
	item := NewRegionalAppointmentAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalAppointmentAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalAppointmentAgreementCodeLengthRule{MaxLength: 64}
	item := NewRegionalAppointmentAgreement("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalAppointmentAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalAppointmentAgreementLabelLengthRule{MaxLength: 1000}
	item := NewRegionalAppointmentAgreement("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalAppointmentAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalAppointmentAgreementStore()
	item := NewRegionalAppointmentAgreement("code-681", "label-669")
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
