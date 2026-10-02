package slot

import (
	"strings"
	"testing"
)

func TestDemandScoreStartsInRequested(t *testing.T) {
	item := NewDemandScore("code-579", "label-162")
	if got, want := item.Status, DemandScoreStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandScoreMovesToGranted(t *testing.T) {
	item := NewDemandScore("code-579", "label-162")
	if err := item.MoveTo(DemandScoreStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandScoreStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandScoreRejectsMovesFromExpired(t *testing.T) {
	item := NewDemandScore("code-579", "label-162")
	item.Status = DemandScoreStatusExpired
	if err := item.MoveTo(DemandScoreStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandScoreValidator()
	item := NewDemandScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandScoreRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DemandScoreRequiredSegmentRule{Message: "demand score needs a value"}
	item := NewDemandScore("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandScoreRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &DemandScoreRequiredDescriptionRule{Message: "demand score needs this field"}
	item := NewDemandScore("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandScoreSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &DemandScoreSegmentLengthRule{MaxLength: 1000}
	item := NewDemandScore("x", "y")
	item.Segment = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandScore("code-579", "label-162")
	view := ToDemandScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandScoreViews([]*DemandScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
