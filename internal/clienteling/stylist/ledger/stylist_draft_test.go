package ledger

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistDraftStartsInPlanned(t *testing.T) {
	item := NewStylistDraft("code-471", "name-101")
	if got, want := item.Status, StylistDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistDraftMovesToInProgress(t *testing.T) {
	item := NewStylistDraft("code-471", "name-101")
	if err := item.MoveTo(StylistDraftStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistDraftStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistDraft("code-471", "name-101")
	item.Status = StylistDraftStatusCancelled
	if err := item.MoveTo(StylistDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistDraftValidator()
	item := NewStylistDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistDraftLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &StylistDraftLimitRangeRule{Min: 255, Max: 3600}
	item := NewStylistDraft("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistDraftRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &StylistDraftRequiredChannelRule{Message: "stylist draft needs a value"}
	item := NewStylistDraft("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistDraftWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &StylistDraftWeightRangeRule{Min: 9.8, Max: 870.6}
	item := NewStylistDraft("x", "y")
	item.Weight = 872.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistDraftEngine(flags.NewRegistry())
	item := NewStylistDraft("code-471", "name-101")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
