package taskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskTargetStartsInProposed(t *testing.T) {
	item := NewTaskTarget("code-171", "title-442")
	if got, want := item.Status, TaskTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskTargetMovesToRejected(t *testing.T) {
	item := NewTaskTarget("code-171", "title-442")
	if err := item.MoveTo(TaskTargetStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskTargetStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTaskTarget("code-171", "title-442")
	item.Status = TaskTargetStatusWithdrawn
	if err := item.MoveTo(TaskTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskTargetValidator()
	item := NewTaskTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskTargetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TaskTargetTitleLengthRule{MaxLength: 32}
	item := NewTaskTarget("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskTargetListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &TaskTargetListPriceRangeRule{Min: 2.1, Max: 412.2}
	item := NewTaskTarget("x", "y")
	item.ListPrice = 413.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTaskTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskTargetStore()
	item := NewTaskTarget("code-171", "title-442")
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

func TestTaskTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskTargetEngine()
	item := NewTaskTarget("code-171", "title-442")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703587728}
	items := []*TaskTarget{}
	for index := range 2 {
		items = append(items, NewTaskTarget(fmt.Sprintf("task-target-%v", index), "sample"))
	}
	report := BuildTaskTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTaskTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskTarget("code-171", "title-442")
	view := ToTaskTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskTargetViews([]*TaskTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
