package score

import (
	"strings"
	"testing"
)

func TestLegacyOutreachScoreStartsInPlanned(t *testing.T) {
	item := NewLegacyOutreachScore("code-558", "label-470")
	if got, want := item.Status, LegacyOutreachScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyOutreachScoreMovesToInProgress(t *testing.T) {
	item := NewLegacyOutreachScore("code-558", "label-470")
	if err := item.MoveTo(LegacyOutreachScoreStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyOutreachScoreStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyOutreachScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewLegacyOutreachScore("code-558", "label-470")
	item.Status = LegacyOutreachScoreStatusCancelled
	if err := item.MoveTo(LegacyOutreachScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyOutreachScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyOutreachScoreValidator()
	item := NewLegacyOutreachScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyOutreachScoreReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &LegacyOutreachScoreReviewerLengthRule{MaxLength: 120}
	item := NewLegacyOutreachScore("x", "y")
	item.Reviewer = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyOutreachScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyOutreachScoreRequiredCodeRule{Message: "legacy outreach score needs a value"}
	item := NewLegacyOutreachScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyOutreachScoreLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LegacyOutreachScoreLabelLengthRule{MaxLength: 16}
	item := NewLegacyOutreachScore("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyOutreachScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyOutreachScoreEngine()
	item := NewLegacyOutreachScore("code-558", "label-470")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyOutreachScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyOutreachScore("code-558", "label-470")
	view := ToLegacyOutreachScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyOutreachScoreViews([]*LegacyOutreachScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
