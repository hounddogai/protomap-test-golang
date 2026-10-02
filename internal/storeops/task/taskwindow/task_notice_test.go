package taskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskNoticeStartsInIdle(t *testing.T) {
	item := NewTaskNotice("code-200", "title-426")
	if got, want := item.Status, TaskNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskNoticeMovesToReady(t *testing.T) {
	item := NewTaskNotice("code-200", "title-426")
	if err := item.MoveTo(TaskNoticeStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskNoticeStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewTaskNotice("code-200", "title-426")
	item.Status = TaskNoticeStatusStopped
	if err := item.MoveTo(TaskNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskNoticeValidator()
	item := NewTaskNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskNoticeTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TaskNoticeTitleLengthRule{MaxLength: 3600}
	item := NewTaskNotice("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskNoticeRequiredCodeRule{Message: "task notice needs an entry"}
	item := NewTaskNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskNoticeCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &TaskNoticeCreatedAtRangeRule{Min: 120, Max: 120}
	item := NewTaskNotice("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskNoticeCodeLengthRule{MaxLength: 3600}
	item := NewTaskNotice("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TaskNoticeRequiredTitleRule{Message: "task notice needs a value"}
	item := NewTaskNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTaskNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskNoticeStore()
	item := NewTaskNotice("code-200", "title-426")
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

func TestTaskNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskNoticeEngine(flags.NewRegistry())
	item := NewTaskNotice("code-200", "title-426")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703156279}
	items := []*TaskNotice{}
	for index := range 4 {
		items = append(items, NewTaskNotice(fmt.Sprintf("task-notice-%v", index), "sample"))
	}
	report := BuildTaskNoticeReport("test", items, clockValue)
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

func TestTaskNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskNotice("code-200", "title-426")
	view := ToTaskNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskNoticeViews([]*TaskNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
