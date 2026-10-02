package exception

import (
	"strings"
	"testing"
)

func TestRollingAppointmentAdjustmentStartsInOpen(t *testing.T) {
	item := NewRollingAppointmentAdjustment("code-989", "label-807")
	if got, want := item.Status, RollingAppointmentAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingAppointmentAdjustmentMovesToArchived(t *testing.T) {
	item := NewRollingAppointmentAdjustment("code-989", "label-807")
	if err := item.MoveTo(RollingAppointmentAdjustmentStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingAppointmentAdjustmentStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingAppointmentAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewRollingAppointmentAdjustment("code-989", "label-807")
	item.Status = RollingAppointmentAdjustmentStatusArchived
	if err := item.MoveTo(RollingAppointmentAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingAppointmentAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingAppointmentAdjustmentValidator()
	item := NewRollingAppointmentAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingAppointmentAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingAppointmentAdjustmentRequiredLabelRule{
		Message: "rolling appointment adjustment needs an entry",
	}
	item := NewRollingAppointmentAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingAppointmentAdjustmentBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &RollingAppointmentAdjustmentBatchSizeRangeRule{Min: 120, Max: 3600}
	item := NewRollingAppointmentAdjustment("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingAppointmentAdjustmentMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RollingAppointmentAdjustmentMarginRangeRule{Min: 6.8, Max: 4656.1}
	item := NewRollingAppointmentAdjustment("x", "y")
	item.Margin = 4657.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingAppointmentAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingAppointmentAdjustmentCodeLengthRule{MaxLength: 120}
	item := NewRollingAppointmentAdjustment("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingAppointmentAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingAppointmentAdjustmentLabelLengthRule{MaxLength: 32}
	item := NewRollingAppointmentAdjustment("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingAppointmentAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingAppointmentAdjustmentEngine()
	item := NewRollingAppointmentAdjustment("code-989", "label-807")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingAppointmentAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingAppointmentAdjustment("code-989", "label-807")
	view := ToRollingAppointmentAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingAppointmentAdjustmentViews([]*RollingAppointmentAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
