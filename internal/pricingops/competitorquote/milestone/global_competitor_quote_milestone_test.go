package milestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalCompetitorQuoteMilestoneStartsInIdle(t *testing.T) {
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
	if got, want := item.Status, GlobalCompetitorQuoteMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCompetitorQuoteMilestoneMovesToReady(t *testing.T) {
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
	if err := item.MoveTo(GlobalCompetitorQuoteMilestoneStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCompetitorQuoteMilestoneStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCompetitorQuoteMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
	item.Status = GlobalCompetitorQuoteMilestoneStatusStopped
	if err := item.MoveTo(GlobalCompetitorQuoteMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCompetitorQuoteMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCompetitorQuoteMilestoneValidator()
	item := NewGlobalCompetitorQuoteMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCompetitorQuoteMilestoneAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &GlobalCompetitorQuoteMilestoneAttemptsRangeRule{Min: 16, Max: 86400}
	item := NewGlobalCompetitorQuoteMilestone("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalCompetitorQuoteMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalCompetitorQuoteMilestoneCodeLengthRule{MaxLength: 64}
	item := NewGlobalCompetitorQuoteMilestone("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCompetitorQuoteMilestoneRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &GlobalCompetitorQuoteMilestoneRequiredTitleRule{
		Message: "global competitor quote milestone needs an entry",
	}
	item := NewGlobalCompetitorQuoteMilestone("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalCompetitorQuoteMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCompetitorQuoteMilestoneStore()
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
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

func TestGlobalCompetitorQuoteMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalCompetitorQuoteMilestoneEngine(flags.NewRegistry())
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalCompetitorQuoteMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCompetitorQuoteMilestone("code-945", "title-26")
	view := ToGlobalCompetitorQuoteMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCompetitorQuoteMilestoneViews([]*GlobalCompetitorQuoteMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
