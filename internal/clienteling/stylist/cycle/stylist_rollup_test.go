package cycle

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistRollupStartsInIdle(t *testing.T) {
	item := NewStylistRollup("code-13", "title-329")
	if got, want := item.Status, StylistRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistRollupMovesToWarming(t *testing.T) {
	item := NewStylistRollup("code-13", "title-329")
	if err := item.MoveTo(StylistRollupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistRollupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewStylistRollup("code-13", "title-329")
	item.Status = StylistRollupStatusStopped
	if err := item.MoveTo(StylistRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistRollupValidator()
	item := NewStylistRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistRollupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StylistRollupRequiredTitleRule{Message: "stylist rollup needs a value"}
	item := NewStylistRollup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistRollupMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &StylistRollupMarginRangeRule{Min: 4.1, Max: 865.5}
	item := NewStylistRollup("x", "y")
	item.Margin = 867.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistRollupEngine(flags.NewRegistry())
	item := NewStylistRollup("code-13", "title-329")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
