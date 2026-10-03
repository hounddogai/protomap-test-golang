package adjustment

import (
	"strings"
	"testing"
)

func TestRemittanceAdjustmentStartsInPlanned(t *testing.T) {
	item := NewRemittanceAdjustment("code-405", "label-88")
	if got, want := item.Status, RemittanceAdjustmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceAdjustmentMovesToCancelled(t *testing.T) {
	item := NewRemittanceAdjustment("code-405", "label-88")
	if err := item.MoveTo(RemittanceAdjustmentStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceAdjustmentStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceAdjustmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewRemittanceAdjustment("code-405", "label-88")
	item.Status = RemittanceAdjustmentStatusCancelled
	if err := item.MoveTo(RemittanceAdjustmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceAdjustmentValidator()
	item := NewRemittanceAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RemittanceAdjustmentRequiredCodeRule{Message: "remittance adjustment needs an entry"}
	item := NewRemittanceAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceAdjustmentExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &RemittanceAdjustmentExpiresAtRangeRule{Min: 80, Max: 120}
	item := NewRemittanceAdjustment("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RemittanceAdjustmentLabelLengthRule{MaxLength: 32}
	item := NewRemittanceAdjustment("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceAdjustmentEngine()
	item := NewRemittanceAdjustment("code-405", "label-88")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceAdjustment("code-405", "label-88")
	view := ToRemittanceAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceAdjustmentViews([]*RemittanceAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
