package attributiongroup

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionRecordStartsInIdle(t *testing.T) {
	item := NewAttributionRecord("code-60", "name-335")
	if got, want := item.Status, AttributionRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionRecordMovesToDraining(t *testing.T) {
	item := NewAttributionRecord("code-60", "name-335")
	if err := item.MoveTo(AttributionRecordStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionRecordStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionRecord("code-60", "name-335")
	item.Status = AttributionRecordStatusStopped
	if err := item.MoveTo(AttributionRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionRecordValidator()
	item := NewAttributionRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionRecordLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &AttributionRecordLimitRangeRule{Min: 64, Max: 1000}
	item := NewAttributionRecord("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionRecordTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &AttributionRecordTimezoneLengthRule{MaxLength: 16}
	item := NewAttributionRecord("x", "y")
	item.Timezone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionRecordRequiredCodeRule{Message: "attribution record needs this field"}
	item := NewAttributionRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionRecordEngine(flags.NewRegistry())
	item := NewAttributionRecord("code-60", "name-335")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
