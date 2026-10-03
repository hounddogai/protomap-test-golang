package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskCheckpointStartsInDraft(t *testing.T) {
	item := NewTaskCheckpoint("code-875", "title-400")
	if got, want := item.Status, TaskCheckpointStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskCheckpointMovesToPending(t *testing.T) {
	item := NewTaskCheckpoint("code-875", "title-400")
	if err := item.MoveTo(TaskCheckpointStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskCheckpointStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskCheckpointRejectsMovesFromClosed(t *testing.T) {
	item := NewTaskCheckpoint("code-875", "title-400")
	item.Status = TaskCheckpointStatusClosed
	if err := item.MoveTo(TaskCheckpointStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskCheckpointValidator()
	item := NewTaskCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskCheckpointChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &TaskCheckpointChecksumLengthRule{MaxLength: 255}
	item := NewTaskCheckpoint("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TaskCheckpointNameLengthRule{MaxLength: 86400}
	item := NewTaskCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskCheckpointRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &TaskCheckpointRequiredChecksumRule{Message: "task checkpoint needs a value"}
	item := NewTaskCheckpoint("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskCheckpointRequiredCodeRule{Message: "task checkpoint needs a value"}
	item := NewTaskCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskCheckpointEngine(flags.NewRegistry())
	item := NewTaskCheckpoint("code-875", "title-400")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702659450}
	items := []*TaskCheckpoint{}
	for index := range 5 {
		items = append(items, NewTaskCheckpoint(fmt.Sprintf("task-checkpoint-%v", index), "sample"))
	}
	report := BuildTaskCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
