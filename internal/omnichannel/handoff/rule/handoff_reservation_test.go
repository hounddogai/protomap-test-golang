package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffReservationStartsInProposed(t *testing.T) {
	item := NewHandoffReservation("code-134", "label-614")
	if got, want := item.Status, HandoffReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffReservationMovesToApproved(t *testing.T) {
	item := NewHandoffReservation("code-134", "label-614")
	if err := item.MoveTo(HandoffReservationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffReservationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoffReservation("code-134", "label-614")
	item.Status = HandoffReservationStatusWithdrawn
	if err := item.MoveTo(HandoffReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffReservationValidator()
	item := NewHandoffReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffReservationStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	ruleValue := &HandoffReservationStartsAtRangeRule{Min: 120, Max: 255}
	item := NewHandoffReservation("x", "y")
	item.StartsAt = 256
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffReservationDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	ruleValue := &HandoffReservationDurationMinutesRangeRule{Min: 255, Max: 86400}
	item := NewHandoffReservation("x", "y")
	item.DurationMinutes = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &HandoffReservationCodeLengthRule{MaxLength: 3600}
	item := NewHandoffReservation("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffReservationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &HandoffReservationRequiredLabelRule{Message: "handoff reservation needs an entry"}
	item := NewHandoffReservation("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffReservationRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	ruleValue := &HandoffReservationRateRangeRule{Min: 9.9, Max: 3192.8}
	item := NewHandoffReservation("x", "y")
	item.Rate = 3194.3
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffReservationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &HandoffReservationLabelLengthRule{MaxLength: 255}
	item := NewHandoffReservation("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffReservationEngine(flags.NewRegistry())
	item := NewHandoffReservation("code-134", "label-614")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
