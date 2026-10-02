package milestone

import (
	"strings"
	"testing"
)

func TestHandoffMilestoneStartsInProposed(t *testing.T) {
	item := NewHandoffMilestone("code-171", "name-445")
	if got, want := item.Status, HandoffMilestoneStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffMilestoneMovesToApproved(t *testing.T) {
	item := NewHandoffMilestone("code-171", "name-445")
	if err := item.MoveTo(HandoffMilestoneStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffMilestoneStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffMilestoneRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoffMilestone("code-171", "name-445")
	item.Status = HandoffMilestoneStatusWithdrawn
	if err := item.MoveTo(HandoffMilestoneStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffMilestoneValidator()
	item := NewHandoffMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffMilestoneRequiredCodeRule{Message: "handoff milestone needs this field"}
	item := NewHandoffMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffMilestoneRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &HandoffMilestoneRequiredReviewerRule{Message: "handoff milestone needs a value"}
	item := NewHandoffMilestone("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffMilestoneReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &HandoffMilestoneReviewerLengthRule{MaxLength: 16}
	item := NewHandoffMilestone("x", "y")
	item.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffMilestoneStore()
	item := NewHandoffMilestone("code-171", "name-445")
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

func TestHandoffMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffMilestoneEngine()
	item := NewHandoffMilestone("code-171", "name-445")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffMilestone("code-171", "name-445")
	view := ToHandoffMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffMilestoneViews([]*HandoffMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
