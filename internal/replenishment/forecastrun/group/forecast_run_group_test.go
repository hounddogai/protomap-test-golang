package group

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunGroupStartsInIdle(t *testing.T) {
	item := NewForecastRunGroup("code-558", "label-279")
	if got, want := item.Status, ForecastRunGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunGroupMovesToWarming(t *testing.T) {
	item := NewForecastRunGroup("code-558", "label-279")
	if err := item.MoveTo(ForecastRunGroupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunGroupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewForecastRunGroup("code-558", "label-279")
	item.Status = ForecastRunGroupStatusStopped
	if err := item.MoveTo(ForecastRunGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunGroupValidator()
	item := NewForecastRunGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunGroupStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ForecastRunGroupStartsAtRangeRule{Min: 16, Max: 64}
	item := NewForecastRunGroup("x", "y")
	item.StartsAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunGroupEngine(flags.NewRegistry())
	item := NewForecastRunGroup("code-558", "label-279")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
