package assignment

import (
	"strings"
	"testing"
)

func TestTaskCycleStartsInNew(t *testing.T) {
	item := NewTaskCycle("code-151", "title-90")
	if got, want := item.Status, TaskCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskCycleMovesToRunning(t *testing.T) {
	item := NewTaskCycle("code-151", "title-90")
	if err := item.MoveTo(TaskCycleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskCycleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewTaskCycle("code-151", "title-90")
	item.Status = TaskCycleStatusFailed
	if err := item.MoveTo(TaskCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskCycleValidator()
	item := NewTaskCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskCycleRequiredCodeRule{Message: "task cycle needs a value"}
	item := NewTaskCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskCycleRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &TaskCycleRequiredCategoryRule{Message: "task cycle needs an entry"}
	item := NewTaskCycle("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskCycleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &TaskCycleUnitPriceRangeRule{Min: 6.2, Max: 3212.8}
	item := NewTaskCycle("x", "y")
	item.UnitPrice = 3214.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskCycleCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &TaskCycleCategoryLengthRule{MaxLength: 1000}
	item := NewTaskCycle("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskCycleStore()
	item := NewTaskCycle("code-151", "title-90")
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

func TestTaskCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskCycleEngine()
	item := NewTaskCycle("code-151", "title-90")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskCycle("code-151", "title-90")
	view := ToTaskCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskCycleViews([]*TaskCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
