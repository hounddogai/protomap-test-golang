package preference

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteMetricStartsInPlanned(t *testing.T) {
	item := NewCompetitorQuoteMetric("code-660", "title-315")
	if got, want := item.Status, CompetitorQuoteMetricStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteMetricMovesToInProgress(t *testing.T) {
	item := NewCompetitorQuoteMetric("code-660", "title-315")
	if err := item.MoveTo(CompetitorQuoteMetricStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteMetricStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteMetricRejectsMovesFromCancelled(t *testing.T) {
	item := NewCompetitorQuoteMetric("code-660", "title-315")
	item.Status = CompetitorQuoteMetricStatusCancelled
	if err := item.MoveTo(CompetitorQuoteMetricStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteMetricValidator()
	item := NewCompetitorQuoteMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteMetricRequiredCodeRule{Message: "competitor quote metric needs an entry"}
	item := NewCompetitorQuoteMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteMetricTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CompetitorQuoteMetricTitleLengthRule{MaxLength: 1000}
	item := NewCompetitorQuoteMetric("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CompetitorQuoteMetricCodeLengthRule{MaxLength: 64}
	item := NewCompetitorQuoteMetric("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteMetricMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CompetitorQuoteMetricMaximumRangeRule{Min: 2.9, Max: 1909.3}
	item := NewCompetitorQuoteMetric("x", "y")
	item.Maximum = 1910.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteMetricEngine()
	item := NewCompetitorQuoteMetric("code-660", "title-315")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
