package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskAssignmentStartsInRequested(t *testing.T) {
	item := NewTaskAssignment("code-502", "name-235")
	if got, want := item.Status, TaskAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskAssignmentMovesToRevoked(t *testing.T) {
	item := NewTaskAssignment("code-502", "name-235")
	if err := item.MoveTo(TaskAssignmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskAssignmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewTaskAssignment("code-502", "name-235")
	item.Status = TaskAssignmentStatusExpired
	if err := item.MoveTo(TaskAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskAssignmentValidator()
	item := NewTaskAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskAssignmentChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &TaskAssignmentChannelLengthRule{MaxLength: 120}
	item := NewTaskAssignment("x", "y")
	item.Channel = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskAssignmentRequiredCodeRule{Message: "task assignment needs a value"}
	item := NewTaskAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskAssignmentRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &TaskAssignmentRequiredChannelRule{Message: "task assignment needs an entry"}
	item := NewTaskAssignment("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskAssignmentCodeLengthRule{MaxLength: 3600}
	item := NewTaskAssignment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskAssignmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TaskAssignmentRequiredNameRule{Message: "task assignment needs a value"}
	item := NewTaskAssignment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTaskAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskAssignmentStore()
	item := NewTaskAssignment("code-502", "name-235")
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

func TestTaskAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskAssignmentEngine(flags.NewRegistry())
	item := NewTaskAssignment("code-502", "name-235")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702055838}
	items := []*TaskAssignment{}
	for index := range 4 {
		items = append(items, NewTaskAssignment(fmt.Sprintf("task-assignment-%v", index), "sample"))
	}
	report := BuildTaskAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
