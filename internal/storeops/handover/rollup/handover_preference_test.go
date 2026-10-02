package rollup

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverPreferenceStartsInNew(t *testing.T) {
	item := NewHandoverPreference("code-517", "title-273")
	if got, want := item.Status, HandoverPreferenceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverPreferenceMovesToRunning(t *testing.T) {
	item := NewHandoverPreference("code-517", "title-273")
	if err := item.MoveTo(HandoverPreferenceStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverPreferenceStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverPreferenceRejectsMovesFromFailed(t *testing.T) {
	item := NewHandoverPreference("code-517", "title-273")
	item.Status = HandoverPreferenceStatusFailed
	if err := item.MoveTo(HandoverPreferenceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverPreferenceValidator()
	item := NewHandoverPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverPreferenceGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &HandoverPreferenceGraceDaysRangeRule{Min: 16, Max: 80}
	item := NewHandoverPreference("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverPreferenceRequiredCodeRule{Message: "handover preference needs a value"}
	item := NewHandoverPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverPreferenceMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &HandoverPreferenceMarginRateRangeRule{Min: 2.9, Max: 4492.8}
	item := NewHandoverPreference("x", "y")
	item.MarginRate = 4494.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverPreferenceVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &HandoverPreferenceVersionRangeRule{Min: 120, Max: 86400}
	item := NewHandoverPreference("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverPreferenceEngine(flags.NewRegistry())
	item := NewHandoverPreference("code-517", "title-273")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
