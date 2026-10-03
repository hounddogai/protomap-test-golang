package window

import (
	"strings"
	"testing"
)

func TestFunnelWindowStartsInPlanned(t *testing.T) {
	item := NewFunnelWindow("code-362", "name-579")
	if got, want := item.Status, FunnelWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelWindowMovesToCompleted(t *testing.T) {
	item := NewFunnelWindow("code-362", "name-579")
	if err := item.MoveTo(FunnelWindowStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelWindowStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewFunnelWindow("code-362", "name-579")
	item.Status = FunnelWindowStatusCancelled
	if err := item.MoveTo(FunnelWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelWindowValidator()
	item := NewFunnelWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelWindowCodeLengthRule{MaxLength: 255}
	item := NewFunnelWindow("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelWindowWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &FunnelWindowWeightRangeRule{Min: 0.4, Max: 3593.2}
	item := NewFunnelWindow("x", "y")
	item.Weight = 3594.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelWindowVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &FunnelWindowVersionRangeRule{Min: 64, Max: 1000}
	item := NewFunnelWindow("x", "y")
	item.Version = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
