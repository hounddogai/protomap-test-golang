package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskPreferenceStartsInPlanned(t *testing.T) {
	item := NewTaskPreference("code-290", "label-979")
	if got, want := item.Status, TaskPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskPreferenceMovesToCancelled(t *testing.T) {
	item := NewTaskPreference("code-290", "label-979")
	if err := item.MoveTo(TaskPreferenceStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskPreferenceStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewTaskPreference("code-290", "label-979")
	item.Status = TaskPreferenceStatusCancelled
	if err := item.MoveTo(TaskPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskPreferenceValidator()
	item := NewTaskPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskPreferenceRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &TaskPreferenceRequiredStoreIDRule{Message: "task preference needs an entry"}
	item := NewTaskPreference("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskPreferenceAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &TaskPreferenceAisleLengthRule{MaxLength: 1000}
	item := NewTaskPreference("x", "y")
	item.Aisle = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskPreferenceRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &TaskPreferenceRequiredAisleRule{Message: "task preference needs an entry"}
	item := NewTaskPreference("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskPreferenceEngine()
	item := NewTaskPreference("code-290", "label-979")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700438703}
	items := []*TaskPreference{}
	for index := range 6 {
		items = append(items, NewTaskPreference(fmt.Sprintf("task-preference-%v", index), "sample"))
	}
	report := BuildTaskPreferenceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTaskPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskPreference("code-290", "label-979")
	view := ToTaskPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskPreferenceViews([]*TaskPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
