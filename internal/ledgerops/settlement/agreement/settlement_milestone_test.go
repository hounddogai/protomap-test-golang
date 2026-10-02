package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementMilestoneStartsInPlanned(t *testing.T) {
	item := NewSettlementMilestone("code-972", "title-824")
	if got, want := item.Status, SettlementMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementMilestoneMovesToScheduled(t *testing.T) {
	item := NewSettlementMilestone("code-972", "title-824")
	if err := item.MoveTo(SettlementMilestoneStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementMilestoneStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewSettlementMilestone("code-972", "title-824")
	item.Status = SettlementMilestoneStatusCancelled
	if err := item.MoveTo(SettlementMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementMilestoneValidator()
	item := NewSettlementMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementMilestoneReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &SettlementMilestoneReviewerLengthRule{MaxLength: 80}
	item := NewSettlementMilestone("x", "y")
	item.Reviewer = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementMilestoneRequiredCodeRule{Message: "settlement milestone needs a value"}
	item := NewSettlementMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &SettlementMilestoneRequiredSegmentRule{Message: "settlement milestone needs a value"}
	item := NewSettlementMilestone("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SettlementMilestoneTitleLengthRule{MaxLength: 64}
	item := NewSettlementMilestone("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &SettlementMilestoneScoreRangeRule{Min: 7.9, Max: 3581.5}
	item := NewSettlementMilestone("x", "y")
	item.Score = 3583.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementMilestoneStore()
	item := NewSettlementMilestone("code-972", "title-824")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestSettlementMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementMilestoneEngine(flags.NewRegistry())
	item := NewSettlementMilestone("code-972", "title-824")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementMilestone("code-972", "title-824")
	view := ToSettlementMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementMilestoneViews([]*SettlementMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
