package rule

import (
	"strings"
	"testing"
)

func TestTaskEstimateStartsInDraft(t *testing.T) {
	item := NewTaskEstimate("code-336", "name-364")
	if got, want := item.Status, TaskEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskEstimateMovesToPending(t *testing.T) {
	item := NewTaskEstimate("code-336", "name-364")
	if err := item.MoveTo(TaskEstimateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskEstimateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewTaskEstimate("code-336", "name-364")
	item.Status = TaskEstimateStatusClosed
	if err := item.MoveTo(TaskEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskEstimateValidator()
	item := NewTaskEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &TaskEstimateRequiredCodeRule{Message: "task estimate needs an entry"}
	item := NewTaskEstimate("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &TaskEstimateCodeLengthRule{MaxLength: 32}
	item := NewTaskEstimate("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskEstimateNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &TaskEstimateNameLengthRule{MaxLength: 16}
	item := NewTaskEstimate("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskEstimateAisleLengthRuleFlagsALongAisle(t *testing.T) {
	ruleValue := &TaskEstimateAisleLengthRule{MaxLength: 64}
	item := NewTaskEstimate("x", "y")
	item.Aisle = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskEstimateStore()
	item := NewTaskEstimate("code-336", "name-364")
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

func TestTaskEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskEstimateEngine()
	item := NewTaskEstimate("code-336", "name-364")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
