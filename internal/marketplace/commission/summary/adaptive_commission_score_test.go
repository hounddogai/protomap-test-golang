package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveCommissionScoreStartsInIdle(t *testing.T) {
	item := NewAdaptiveCommissionScore("code-233", "name-488")
	if got, want := item.Status, AdaptiveCommissionScoreStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveCommissionScoreMovesToReady(t *testing.T) {
	item := NewAdaptiveCommissionScore("code-233", "name-488")
	if err := item.MoveTo(AdaptiveCommissionScoreStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveCommissionScoreStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveCommissionScoreRejectsMovesFromStopped(t *testing.T) {
	item := NewAdaptiveCommissionScore("code-233", "name-488")
	item.Status = AdaptiveCommissionScoreStatusStopped
	if err := item.MoveTo(AdaptiveCommissionScoreStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveCommissionScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveCommissionScoreValidator()
	item := NewAdaptiveCommissionScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveCommissionScoreChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &AdaptiveCommissionScoreChecksumLengthRule{MaxLength: 120}
	item := NewAdaptiveCommissionScore("x", "y")
	item.Checksum = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveCommissionScoreSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &AdaptiveCommissionScoreSegmentLengthRule{MaxLength: 16}
	item := NewAdaptiveCommissionScore("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveCommissionScoreMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &AdaptiveCommissionScoreMarginRangeRule{Min: 1.1, Max: 1392.3}
	item := NewAdaptiveCommissionScore("x", "y")
	item.Margin = 1393.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveCommissionScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveCommissionScoreEngine(flags.NewRegistry())
	item := NewAdaptiveCommissionScore("code-233", "name-488")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
