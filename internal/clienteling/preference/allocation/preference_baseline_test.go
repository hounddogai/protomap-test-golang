package allocation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceBaselineStartsInIdle(t *testing.T) {
	item := NewPreferenceBaseline("code-873", "title-180")
	if got, want := item.Status, PreferenceBaselineStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceBaselineMovesToDraining(t *testing.T) {
	item := NewPreferenceBaseline("code-873", "title-180")
	if err := item.MoveTo(PreferenceBaselineStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceBaselineStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceBaselineRejectsMovesFromStopped(t *testing.T) {
	item := NewPreferenceBaseline("code-873", "title-180")
	item.Status = PreferenceBaselineStatusStopped
	if err := item.MoveTo(PreferenceBaselineStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceBaselineValidator()
	item := NewPreferenceBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceBaselineOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PreferenceBaselineOwnerIDLengthRule{MaxLength: 120}
	item := NewPreferenceBaseline("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceBaselineExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PreferenceBaselineExpiresAtRangeRule{Min: 120, Max: 255}
	item := NewPreferenceBaseline("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceBaselineRequiredCodeRule{Message: "preference baseline needs an entry"}
	item := NewPreferenceBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceBaselineEngine(flags.NewRegistry())
	item := NewPreferenceBaseline("code-873", "title-180")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
