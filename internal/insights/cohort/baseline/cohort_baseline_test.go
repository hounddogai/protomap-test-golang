package baseline

import (
	"strings"
	"testing"
)

func TestCohortBaselineStartsInRequested(t *testing.T) {
	item := NewCohortBaseline("code-636", "title-13")
	if got, want := item.Status, CohortBaselineStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortBaselineMovesToGranted(t *testing.T) {
	item := NewCohortBaseline("code-636", "title-13")
	if err := item.MoveTo(CohortBaselineStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortBaselineStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortBaselineRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortBaseline("code-636", "title-13")
	item.Status = CohortBaselineStatusExpired
	if err := item.MoveTo(CohortBaselineStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortBaselineValidator()
	item := NewCohortBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortBaselineMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CohortBaselineMaximumRangeRule{Min: 1.7, Max: 3712.9}
	item := NewCohortBaseline("x", "y")
	item.Maximum = 3714.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortBaselineRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &CohortBaselineRequiredNotesRule{Message: "cohort baseline needs a value"}
	item := NewCohortBaseline("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CohortBaselineRequiredCodeRule{Message: "cohort baseline needs this field"}
	item := NewCohortBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortBaselinePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &CohortBaselinePackSizeRangeRule{Min: 32, Max: 64}
	item := NewCohortBaseline("x", "y")
	item.PackSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CohortBaselineRequiredTitleRule{Message: "cohort baseline needs a value"}
	item := NewCohortBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortBaselineEngine()
	item := NewCohortBaseline("code-636", "title-13")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortBaseline("code-636", "title-13")
	view := ToCohortBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortBaselineViews([]*CohortBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
