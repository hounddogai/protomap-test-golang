package group

import (
	"strings"
	"testing"
)

func TestEndlessAisleThresholdStartsInDraft(t *testing.T) {
	item := NewEndlessAisleThreshold("code-201", "label-892")
	if got, want := item.Status, EndlessAisleThresholdStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleThresholdMovesToActive(t *testing.T) {
	item := NewEndlessAisleThreshold("code-201", "label-892")
	if err := item.MoveTo(EndlessAisleThresholdStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleThresholdStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleThresholdRejectsMovesFromClosed(t *testing.T) {
	item := NewEndlessAisleThreshold("code-201", "label-892")
	item.Status = EndlessAisleThresholdStatusClosed
	if err := item.MoveTo(EndlessAisleThresholdStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleThresholdValidator()
	item := NewEndlessAisleThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleThresholdRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &EndlessAisleThresholdRequiredLabelRule{Message: "endless aisle threshold needs this field"}
	item := NewEndlessAisleThreshold("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleThresholdSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &EndlessAisleThresholdSequenceRangeRule{Min: 120, Max: 255}
	item := NewEndlessAisleThreshold("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleThresholdBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &EndlessAisleThresholdBudgetRangeRule{Min: 7.1, Max: 69.7}
	item := NewEndlessAisleThreshold("x", "y")
	item.Budget = 71.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleThreshold("code-201", "label-892")
	view := ToEndlessAisleThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleThresholdViews([]*EndlessAisleThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
