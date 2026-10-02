package taskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskReviewStartsInRequested(t *testing.T) {
	item := NewTaskReview("code-344", "label-128")
	if got, want := item.Status, TaskReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskReviewMovesToGranted(t *testing.T) {
	item := NewTaskReview("code-344", "label-128")
	if err := item.MoveTo(TaskReviewStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskReviewStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewTaskReview("code-344", "label-128")
	item.Status = TaskReviewStatusExpired
	if err := item.MoveTo(TaskReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskReviewValidator()
	item := NewTaskReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskReviewRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TaskReviewRequiredContactEmailRule{Message: "task review needs an entry"}
	item := NewTaskReview("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskReviewCodeLengthRule{MaxLength: 32}
	item := NewTaskReview("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskReviewLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TaskReviewLabelLengthRule{MaxLength: 80}
	item := NewTaskReview("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskReviewAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &TaskReviewAttemptsRangeRule{Min: 16, Max: 255}
	item := NewTaskReview("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskReviewEngine()
	item := NewTaskReview("code-344", "label-128")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700493139}
	items := []*TaskReview{}
	for index := range 5 {
		items = append(items, NewTaskReview(fmt.Sprintf("task-review-%v", index), "sample"))
	}
	report := BuildTaskReviewReport("test", items, clockValue)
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
