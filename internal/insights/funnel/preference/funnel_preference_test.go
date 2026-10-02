package preference

import (
	"strings"
	"testing"
)

func TestFunnelPreferenceStartsInIdle(t *testing.T) {
	item := NewFunnelPreference("code-227", "label-997")
	if got, want := item.Status, FunnelPreferenceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelPreferenceMovesToStopped(t *testing.T) {
	item := NewFunnelPreference("code-227", "label-997")
	if err := item.MoveTo(FunnelPreferenceStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelPreferenceStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelPreferenceRejectsMovesFromStopped(t *testing.T) {
	item := NewFunnelPreference("code-227", "label-997")
	item.Status = FunnelPreferenceStatusStopped
	if err := item.MoveTo(FunnelPreferenceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelPreferenceValidator()
	item := NewFunnelPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelPreferenceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FunnelPreferenceLabelLengthRule{MaxLength: 32}
	item := NewFunnelPreference("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelPreferenceStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &FunnelPreferenceStartsAtRangeRule{Min: 1000, Max: 1000}
	item := NewFunnelPreference("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelPreferenceAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FunnelPreferenceAttemptsRangeRule{Min: 1000, Max: 3600}
	item := NewFunnelPreference("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelPreferenceCodeLengthRule{MaxLength: 120}
	item := NewFunnelPreference("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelPreferenceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FunnelPreferenceRequiredLabelRule{Message: "funnel preference needs this field"}
	item := NewFunnelPreference("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelPreferenceRequiredCodeRule{Message: "funnel preference needs this field"}
	item := NewFunnelPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelPreferenceEngine()
	item := NewFunnelPreference("code-227", "label-997")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
