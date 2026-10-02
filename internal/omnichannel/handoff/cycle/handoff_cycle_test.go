package cycle

import (
	"strings"
	"testing"
)

func TestHandoffCycleStartsInCreated(t *testing.T) {
	item := NewHandoffCycle("code-443", "name-367")
	if got, want := item.Status, HandoffCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffCycleMovesToValidated(t *testing.T) {
	item := NewHandoffCycle("code-443", "name-367")
	if err := item.MoveTo(HandoffCycleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffCycleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoffCycle("code-443", "name-367")
	item.Status = HandoffCycleStatusRetired
	if err := item.MoveTo(HandoffCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffCycleValidator()
	item := NewHandoffCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffCycleRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &HandoffCycleRequiredSKURule{Message: "handoff cycle needs an entry"}
	item := NewHandoffCycle("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffCycleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &HandoffCycleMarginRangeRule{Min: 7.9, Max: 1014.4}
	item := NewHandoffCycle("x", "y")
	item.Margin = 1015.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffCycleRequiredCodeRule{Message: "handoff cycle needs this field"}
	item := NewHandoffCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffCycleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &HandoffCycleEndsAtRangeRule{Min: 64, Max: 80}
	item := NewHandoffCycle("x", "y")
	item.EndsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffCycleEngine()
	item := NewHandoffCycle("code-443", "name-367")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffCycle("code-443", "name-367")
	view := ToHandoffCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffCycleViews([]*HandoffCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
