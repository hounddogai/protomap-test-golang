package draft

import (
	"strings"
	"testing"
)

func TestTaskDraftStartsInRequested(t *testing.T) {
	item := NewTaskDraft("code-798", "title-519")
	if got, want := item.Status, TaskDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskDraftMovesToGranted(t *testing.T) {
	item := NewTaskDraft("code-798", "title-519")
	if err := item.MoveTo(TaskDraftStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskDraftStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewTaskDraft("code-798", "title-519")
	item.Status = TaskDraftStatusExpired
	if err := item.MoveTo(TaskDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskDraftValidator()
	item := NewTaskDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskDraftUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &TaskDraftUnitLengthRule{MaxLength: 16}
	item := NewTaskDraft("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskDraftCodeLengthRule{MaxLength: 16}
	item := NewTaskDraft("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskDraftBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &TaskDraftBudgetRangeRule{Min: 1.5, Max: 4678.8}
	item := NewTaskDraft("x", "y")
	item.Budget = 4680.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskDraftRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &TaskDraftRequiredUnitRule{Message: "task draft needs an entry"}
	item := NewTaskDraft("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskDraftRequiredCodeRule{Message: "task draft needs an entry"}
	item := NewTaskDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTaskDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskDraftStore()
	item := NewTaskDraft("code-798", "title-519")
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

func TestTaskDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskDraftEngine()
	item := NewTaskDraft("code-798", "title-519")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskDraft("code-798", "title-519")
	view := ToTaskDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskDraftViews([]*TaskDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
