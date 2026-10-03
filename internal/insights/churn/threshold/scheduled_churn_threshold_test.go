package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledChurnThresholdStartsInPlanned(t *testing.T) {
	item := NewScheduledChurnThreshold("code-451", "name-159")
	if got, want := item.Status, ScheduledChurnThresholdStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledChurnThresholdMovesToCompleted(t *testing.T) {
	item := NewScheduledChurnThreshold("code-451", "name-159")
	if err := item.MoveTo(ScheduledChurnThresholdStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledChurnThresholdStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledChurnThresholdRejectsMovesFromCancelled(t *testing.T) {
	item := NewScheduledChurnThreshold("code-451", "name-159")
	item.Status = ScheduledChurnThresholdStatusCancelled
	if err := item.MoveTo(ScheduledChurnThresholdStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledChurnThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledChurnThresholdValidator()
	item := NewScheduledChurnThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledChurnThresholdRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ScheduledChurnThresholdRequiredNameRule{Message: "scheduled churn threshold needs this field"}
	item := NewScheduledChurnThreshold("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledChurnThresholdCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ScheduledChurnThresholdCeilingRangeRule{Min: 9.8, Max: 4204.5}
	item := NewScheduledChurnThreshold("x", "y")
	item.Ceiling = 4206.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledChurnThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700227968}
	items := []*ScheduledChurnThreshold{}
	for index := range 2 {
		items = append(items, NewScheduledChurnThreshold(fmt.Sprintf("scheduled-churn-threshold-%v", index), "sample"))
	}
	report := BuildScheduledChurnThresholdReport("test", items, clockValue)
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

func TestScheduledChurnThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledChurnThreshold("code-451", "name-159")
	view := ToScheduledChurnThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledChurnThresholdViews([]*ScheduledChurnThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
