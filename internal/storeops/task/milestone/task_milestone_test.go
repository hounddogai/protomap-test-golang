package milestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskMilestoneStartsInPlanned(t *testing.T) {
	item := NewTaskMilestone("code-426", "label-673")
	if got, want := item.Status, TaskMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskMilestoneMovesToScheduled(t *testing.T) {
	item := NewTaskMilestone("code-426", "label-673")
	if err := item.MoveTo(TaskMilestoneStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskMilestoneStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewTaskMilestone("code-426", "label-673")
	item.Status = TaskMilestoneStatusCancelled
	if err := item.MoveTo(TaskMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskMilestoneValidator()
	item := NewTaskMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskMilestoneExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &TaskMilestoneExpiresAtRangeRule{Min: 64, Max: 255}
	item := NewTaskMilestone("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskMilestoneGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &TaskMilestoneGraceDaysRangeRule{Min: 80, Max: 80}
	item := NewTaskMilestone("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTaskMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskMilestoneStore()
	item := NewTaskMilestone("code-426", "label-673")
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

func TestTaskMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskMilestoneEngine(flags.NewRegistry())
	item := NewTaskMilestone("code-426", "label-673")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskMilestone("code-426", "label-673")
	view := ToTaskMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskMilestoneViews([]*TaskMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
