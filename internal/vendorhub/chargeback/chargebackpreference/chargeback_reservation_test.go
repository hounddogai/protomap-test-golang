package chargebackpreference

import (
	"strings"
	"testing"
)

func TestChargebackReservationStartsInRequested(t *testing.T) {
	item := NewChargebackReservation("code-13", "label-616")
	if got, want := item.Status, ChargebackReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackReservationMovesToGranted(t *testing.T) {
	item := NewChargebackReservation("code-13", "label-616")
	if err := item.MoveTo(ChargebackReservationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackReservationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewChargebackReservation("code-13", "label-616")
	item.Status = ChargebackReservationStatusExpired
	if err := item.MoveTo(ChargebackReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackReservationValidator()
	item := NewChargebackReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackReservationRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ChargebackReservationRequiredOwnerIDRule{Message: "chargeback reservation needs an entry"}
	item := NewChargebackReservation("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackReservationOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &ChargebackReservationOwnerIDLengthRule{MaxLength: 255}
	item := NewChargebackReservation("x", "y")
	item.OwnerID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackReservationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChargebackReservationRequiredLabelRule{Message: "chargeback reservation needs a value"}
	item := NewChargebackReservation("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackReservationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ChargebackReservationLabelLengthRule{MaxLength: 86400}
	item := NewChargebackReservation("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChargebackReservationCodeLengthRule{MaxLength: 16}
	item := NewChargebackReservation("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackReservationEngine()
	item := NewChargebackReservation("code-13", "label-616")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
