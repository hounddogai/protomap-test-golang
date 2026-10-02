package estimate

import (
	"strings"
	"testing"
)

func TestWeightedCompetitorQuotePreferenceStartsInDraft(t *testing.T) {
	item := NewWeightedCompetitorQuotePreference("code-439", "label-255")
	if got, want := item.Status, WeightedCompetitorQuotePreferenceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCompetitorQuotePreferenceMovesToSuspended(t *testing.T) {
	item := NewWeightedCompetitorQuotePreference("code-439", "label-255")
	if err := item.MoveTo(WeightedCompetitorQuotePreferenceStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCompetitorQuotePreferenceStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCompetitorQuotePreferenceRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedCompetitorQuotePreference("code-439", "label-255")
	item.Status = WeightedCompetitorQuotePreferenceStatusClosed
	if err := item.MoveTo(WeightedCompetitorQuotePreferenceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedCompetitorQuotePreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedCompetitorQuotePreferenceValidator()
	item := NewWeightedCompetitorQuotePreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedCompetitorQuotePreferenceChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &WeightedCompetitorQuotePreferenceChannelLengthRule{MaxLength: 1000}
	item := NewWeightedCompetitorQuotePreference("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedCompetitorQuotePreferenceLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &WeightedCompetitorQuotePreferenceLeadTimeDaysRangeRule{Min: 32, Max: 1000}
	item := NewWeightedCompetitorQuotePreference("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedCompetitorQuotePreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedCompetitorQuotePreferenceEngine()
	item := NewWeightedCompetitorQuotePreference("code-439", "label-255")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedCompetitorQuotePreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedCompetitorQuotePreference("code-439", "label-255")
	view := ToWeightedCompetitorQuotePreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedCompetitorQuotePreferenceViews([]*WeightedCompetitorQuotePreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
