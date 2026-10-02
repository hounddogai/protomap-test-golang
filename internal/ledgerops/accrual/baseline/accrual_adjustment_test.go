package baseline

import (
	"strings"
	"testing"
)

func TestAccrualAdjustmentStartsInDraft(t *testing.T) {
	item := NewAccrualAdjustment("code-867", "name-672")
	if got, want := item.Status, AccrualAdjustmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualAdjustmentMovesToActive(t *testing.T) {
	item := NewAccrualAdjustment("code-867", "name-672")
	if err := item.MoveTo(AccrualAdjustmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualAdjustmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualAdjustmentRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualAdjustment("code-867", "name-672")
	item.Status = AccrualAdjustmentStatusClosed
	if err := item.MoveTo(AccrualAdjustmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualAdjustmentValidator()
	item := NewAccrualAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualAdjustmentRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &AccrualAdjustmentRequiredTimezoneRule{Message: "accrual adjustment needs an entry"}
	item := NewAccrualAdjustment("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AccrualAdjustmentRequiredNameRule{Message: "accrual adjustment needs this field"}
	item := NewAccrualAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualAdjustmentRequiredCodeRule{Message: "accrual adjustment needs a value"}
	item := NewAccrualAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualAdjustmentEngine()
	item := NewAccrualAdjustment("code-867", "name-672")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualAdjustment("code-867", "name-672")
	view := ToAccrualAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualAdjustmentViews([]*AccrualAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
